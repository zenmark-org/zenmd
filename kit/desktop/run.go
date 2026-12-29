package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Options configures Run. The app makes Sink, Dialogs and Windows first (its
// session needs them before the application exists) and Run binds them.
type Options struct {
	Name        string // window title and app name
	Description string
	Assets      fs.FS // the app's frontend
	// Middleware wraps the asset server (an app's session routes and its CSP).
	Middleware application.Middleware
	Services   []application.Service
	Sink       *Sink
	Dialogs    *DialogSet
	Windows    *Windows

	// OnCreated runs once the application and the main window exist, before
	// the menu is built and the loop starts.
	OnCreated func(a *application.App, w *application.WebviewWindow)
	// Menu builds the menu bar.
	Menu func(a *application.App, w *application.WebviewWindow) *application.Menu
	// OnStarted runs in its own goroutine once the main window is maximised
	// (or one second later): open what was asked for at launch, show prompts,
	// open the startup editor. A non-nil error is shown in a dialog.
	OnStarted func(a *application.App, w *application.WebviewWindow) error
	// OpenWith handles a file or folder handed over by Finder ("Open With",
	// `open -a`) once editor windows closed; it returns what to emit as
	// OpenedEvent, or nil to emit nothing (cancelled by the user).
	OpenWith    func(path string) (any, error)
	OpenedEvent string
	// OnDrop takes files dropped on the main window before OpenWith does; true means they were used.
	OnDrop func(files []string) bool
	// OnShutdown runs when the application is about to terminate, after the main window and every editor
	// settled (unsaved changes asked about). The updates feature starts its installer here.
	OnShutdown func()
	// OnQuitCancelled runs when the user cancels a quit at an unsaved-changes prompt.
	OnQuitCancelled func()
}

// launchArg reports whether an "open file" event only repeats one of the
// process's own arguments, or is not an absolute path (Finder and `open -a`
// always send absolute paths).
func launchArg(path string, args []string) bool {
	if !filepath.IsAbs(path) {
		return true
	}
	for _, a := range args {
		if a == path {
			return true
		}
		if abs, err := filepath.Abs(a); err == nil && abs == path {
			return true
		}
	}
	return false
}

// handleOpenWith is what Finder's "Open With" does with a file or folder: editor windows close first (one may
// keep its unsaved changes, which stops it), then the app opens it (OpenWith decides how: a markdown file opens
// alone, a folder or a file of a project opens the folder) and the window gets what it answers as OpenedEvent.
// args are the process's own arguments: macOS also reports those as "open file" events (`zenmd edit a.md` ->
// "edit", "a.md"), which the CLI has handled already; reopening them closed the workspace.
func handleOpenWith(path string, args []string, o Options, closeEditors func() bool, emit func(string, any), warn func(title, msg string)) {
	if launchArg(path, args) {
		return
	}
	if !closeEditors() {
		return // an editor kept its unsaved changes
	}
	payload, err := o.OpenWith(path)
	if err != nil {
		warn("Could not open", err.Error())
		return
	}
	if payload != nil {
		emit(o.OpenedEvent, payload)
	}
}

// Run creates the application and its main window and blocks until it exits.
func Run(o Options) error {
	if o.Sink == nil || o.Dialogs == nil || o.Windows == nil {
		return errors.New("desktop: Options needs Sink, Dialogs and Windows")
	}
	windows := o.Windows
	platformStart()
	// A second launch on Windows opens its path in this app (set once the main window exists).
	var secondLaunch func(application.SecondInstanceData)
	a := application.New(application.Options{
		SingleInstance: singleInstance(func(d application.SecondInstanceData) {
			if secondLaunch != nil {
				secondLaunch(d)
			}
		}),
		Name:        o.Name,
		Description: o.Description,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(o.Assets),
			Middleware: o.Middleware,
		},
		Services: o.Services,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// Quitting goes through the main window's close: editors first.
		ShouldQuit: func() bool { return windows == nil || windows.ShouldQuit() },
		OnShutdown: o.OnShutdown,
	})
	o.Sink.attach(a)
	o.Dialogs.app = a

	windows.o.Emit = func(name string, data any) { a.Event.Emit(name, data) }
	windows.o.New = wailsWindowFactory(a, windows)

	win := a.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:   MainWindowName,
		Title:  o.Name,
		Width:  1100, // replaced by the screen's work area at start (ApplicationStarted)
		Height: 720,
		URL:    "/",
		// Files dragged from Finder open like Open With does (app/file-drop).
		EnableFileDrop: o.OpenWith != nil,
		// Hidden until the frontend drew its first screen (eventAppReady), so
		// the launch shows no blank or half-drawn window.
		Hidden: true,
		// Windows: the menu bar is in the window (the application menu, menu.go); macOS ignores it.
		UseApplicationMenu: true,
		// Element full screen, for the slides layout's full page (F).
		Mac: application.MacWindow{
			WebviewPreferences: application.MacWebviewPreferences{FullscreenEnabled: application.Enabled},
		},
	})
	o.Dialogs.bind(a, win, windows.CloseEditorsWait)
	windows.SetMain(win)
	wireWindow(win, MainWindowName, windows)
	a.Event.On(eventClose, replyHandler(windows, ReplyClose))
	a.Event.On(eventClosePending, replyHandler(windows, ReplyPending))
	cancel := replyHandler(windows, ReplyCancel)
	a.Event.On(eventCloseCancel, func(e *application.CustomEvent) {
		cancel(e)
		if o.OnQuitCancelled != nil {
			o.OnQuitCancelled()
		}
	})
	if o.OnCreated != nil {
		o.OnCreated(a, win)
	}

	ready := newReadyGate()
	a.Event.On(eventAppReady, func(*application.CustomEvent) { ready.Ready() })

	a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		// Fill the screen's usable area (not macOS full-screen mode). The window
		// is hidden, so it gets the work area's frame now and appears at full
		// size: no Maximise, which macOS ignores on a hidden window
		// (StartState: WindowStateMaximised had no effect) and animates (zoom:)
		// on a shown one. A frame equal to the work area is the zoomed frame.
		// Size first, then position: Wails' SetPosition keeps the current height
		// when it turns the top-left y into macOS's bottom-left origin, so the
		// other order (and SetBounds) leaves the frame off the work area.
		// The window's own screen, from macOS: a.Screen.GetPrimary() is still nil
		// here (Wails fills its screen list lazily).
		if s, _ := win.GetScreen(); s != nil {
			win.SetSize(s.WorkArea.Width, s.WorkArea.Height)
			win.SetPosition(s.WorkArea.X, s.WorkArea.Y)
		}
		go func() {
			// Shown when the frontend is ready, or after showTimeout, so that it
			// never stays hidden (and its error screen is seen). Editor windows
			// are sized from the main window (90%), so the startup editor opens
			// after this, when the frame is final.
			showWhenReady(ready, time.After(showTimeout), func() {
				win.Show()
				a.Event.Emit(eventAppShown, nil)
			})
			if o.OnStarted != nil {
				if err := o.OnStarted(a, win); err != nil {
					a.Dialog.Warning().SetTitle("Could not edit").SetMessage(err.Error()).Show()
				}
			}
		}()
	})

	// Finder "Open With" and `open -a <app> <path>`. When it arrives before
	// the frontend asked for Startup, the frontend simply starts there.
	if o.OpenWith != nil {
		a.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
			go handleOpenWith(e.Context().Filename(), os.Args[1:], o, windows.CloseEditorsWait, o.Sink.Emit, func(title, msg string) {
				a.Dialog.Warning().SetTitle(title).SetMessage(msg).Show()
			})
		})
	}

	// A second launch (Windows): bring the window to the front and open what it was given, like a drop.
	if o.OpenWith != nil {
		secondLaunch = func(d application.SecondInstanceData) {
			win.Show()
			win.Focus()
			if paths := secondLaunchPaths(d.Args, d.WorkingDir); len(paths) > 0 {
				go handleDrop(paths, o, windows.CloseEditorsWait, o.Sink.Emit, func(title, msg string) {
					a.Dialog.Warning().SetTitle(title).SetMessage(msg).Show()
				})
			}
		}
	}

	// Files dropped on the main window (the page marks the body as the drop target).
	if o.OpenWith != nil {
		win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
			files := e.Context().DroppedFiles()
			go func() {
				if o.OnDrop != nil && o.OnDrop(files) {
					return
				}
				handleDrop(files, o, windows.CloseEditorsWait, o.Sink.Emit, func(title, msg string) {
					a.Dialog.Warning().SetTitle(title).SetMessage(msg).Show()
				})
			}()
		})
	}

	if o.Menu != nil {
		a.Menu.Set(o.Menu(a, win))
	}
	return a.Run()
}
