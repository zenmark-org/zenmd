package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/mcp"
	"github.com/zenmark-org/zenmd/engine/session"
)

const mcpUsage = `Usage: zenmd mcp [folder] [--allow-add]

Serve one folder to an AI agent through the Model Context Protocol (MCP), on standard input and
standard output. The agent starts it; it opens no port, needs no window and runs no plugin script.
The folder is the current one by default. Only markdown pages inside it are read. Nothing is written
unless adding pages is turned on.

  --allow-add  let the agent add new pages from the folder's page templates, with their pictures. Only
               this flag turns it on, never the folder's settings. No file is ever replaced or deleted.

Tools: list_pages, read_page, search, check, glossary and selection (the text you shared with
Share with Agents in Zenmark, only for this folder and for an hour). With --allow-add also
page_templates and add_page.

Add it to Claude Code:

  claude mcp add zenmark -- zenmd mcp '/path/to/folder'

Standard output holds protocol messages only; a short log of what was asked and how much was
answered (never page text, queries or selections) goes to standard error. Exit code 0 when the agent
closes the input, 1 on an error and 2 for a wrong request.
`

// runMCP is `zenmd mcp [folder] [--allow-add]`. It opens the folder headless, as zenmd search and check do, and answers MCP on
// in and stdout until in ends or the process is interrupted.
func runMCP(args []string, cwd string, in io.Reader, stdout, stderr io.Writer) int {
	var pos []string
	onlyArgs, allowAdd := false, false
	for _, arg := range args {
		switch {
		case onlyArgs:
			pos = append(pos, arg)
		case arg == "--":
			onlyArgs = true
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, mcpUsage)
			return 0
		case arg == "--allow-add":
			allowAdd = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		default:
			pos = append(pos, arg)
		}
	}
	if len(pos) > 1 {
		return fail(stderr, usageError("more than one folder given"))
	}
	dir := cwd
	if len(pos) == 1 {
		dir = pos[0]
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(cwd, dir)
		}
	}
	dir = filepath.Clean(dir)
	switch fi, err := os.Stat(dir); {
	case err != nil:
		return fail(stderr, errors.New(paths0(pos)+": no such folder"))
	case !fi.IsDir():
		return fail(stderr, errors.New(paths0(pos)+": mcp takes a folder, not a file"))
	}

	printNotices(stderr, loadConfig(dir))
	globalPath, _ := config.GlobalPath()
	s := session.New(session.Options{GlobalPath: globalPath, Version: Version})
	defer s.Close()
	if err := s.Open(dir); err != nil {
		return fail(stderr, err)
	}
	mcp.Version = Version
	mcp.Logger = slog.New(slog.NewTextHandler(stderr, nil))
	shared := func() (mcp.Shared, bool) {
		if globalPath == "" {
			return mcp.Shared{}, false
		}
		return mcp.ReadShare(globalPath)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := mcp.Serve(ctx, s, shared, in, stdout, mcp.WithAdd(mcp.AddOptions{Allow: allowAdd,
		PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), GlobalPath: globalPath})); err != nil {
		return fail(stderr, err)
	}
	return 0
}
