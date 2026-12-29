package pageimport

import (
	"io/fs"
	"sync"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// Options are one import.
type Options struct {
	Root     string // the open folder
	Template string // a page template id
	Folder   string // the category chosen by the user, "" to take the agent's
	Name     string // the file name chosen by the user, "" to take the title
	Dish     string // the photo that shows the dish (it may be one of Files); it is never sent
	Files    []string
	// Attached are the photos chosen with a text file (engine/import-text-photos). They are never sent.
	Attached []Attached
	// KeepOriginal saves the prepared photos in assets/originals/ and links to them from source.
	KeepOriginal bool
	// NoPictures leaves the pictures of the photos or of the text file out (engine/import-images).
	NoPictures bool
	// CoverPicture says the draft has a cover picture, so its name must have no picture yet. Parse and Save set it
	// for themselves; the app sets it for FreeName.
	CoverPicture bool

	// PageTemplates are the built-in page templates and Plugins the built-in plugins: the app and the command line set
	// them (engine packages don't import builtins). Nil is none.
	PageTemplates fs.FS
	Plugins       *plugins.Registry
	// GlobalPath is config.yml ("" for none): where your own page templates are.
	GlobalPath string
	// Cache keeps the prepared photos, so that what is shown, sent and saved is the same; nil prepares each time.
	Cache *Cache
	// Problems is what zenmd check finds in the page text at rel (a path in the folder); nil opens the folder to ask.
	Problems func(rel, text string) []string
}

// plugins are the manifests of the build's plugins.
func (o Options) plugins() []plugins.Manifest {
	if o.Plugins == nil {
		return nil
	}
	return o.Plugins.All()
}

// Folder is a category: a folder of the folder with an index page. Path "." is the top.
type Folder struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// Draft is a page that is not saved yet.
type Draft struct {
	Folder  string   `json:"folder"` // "" when none fits
	Name    string   `json:"name"`   // without .md
	Text    string   `json:"text"`
	Folders []Folder `json:"folders"`
	Check   []string `json:"check"` // what to check before saving
	// Pictures are the pictures found, cut out at Save. Steps is how many numbered steps the page has, under the
	// heading StepHeading.
	Pictures    []Picture `json:"pictures"`
	Steps       int       `json:"steps"`
	StepHeading string    `json:"stepHeading"`
}

// File is a file that Save writes.
type File struct {
	Path string // in the folder
	Size int
	data []byte
}

// Cache holds prepared photos by path.
type Cache struct {
	mu sync.Mutex
	m  map[string][]byte
}
