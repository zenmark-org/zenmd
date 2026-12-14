package session_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"

	"github.com/zenmark-org/zenmd/engine/session"
)

// Open examples/showcase, list the tree, render README.md and build the site.
func Example_renderFolder() {
	runtime := fstest.MapFS{
		"static/zen.js":  {Data: []byte("/* runtime */")},
		"static/zen.css": {Data: []byte("/* styles */")},
	}
	s := session.New(session.Options{Runtime: runtime})
	defer s.Close()
	demo := filepath.Join("..", "..", "examples", "showcase")
	if err := s.Open(demo); err != nil {
		fmt.Println(err)
		return
	}
	ws := s.Workspace()
	fmt.Println(ws.Name, ws.Home)
	pg, err := s.Page(ws.Home)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(strings.Contains(pg.HTML, "<h1"))
	out, err := os.MkdirTemp("", "zenmd-example")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(out)
	res, err := s.Build(context.Background(), session.BuildOptions{Out: filepath.Join(out, "site"), Portable: true}, nil)
	fmt.Println(err, res.Pages > 0)
	// Output:
	// showcase README.md
	// true
	// <nil> true
}

// run is the program shown in docs/public/zenmd/how-tos/embed-the-engine.md.
// Keep the two the same.
func run(folder, out string) error {
	s := session.New(session.Options{})
	defer s.Close()
	if err := s.Open(folder); err != nil {
		return err
	}
	ws := s.Workspace()
	fmt.Println(ws.Name, ws.Home)
	page, err := s.Page(ws.Home)
	if err != nil {
		return err
	}
	fmt.Println(page.Title, len(page.HTML) > 0)
	res, err := s.Build(context.Background(), session.BuildOptions{Out: out, Portable: true}, nil)
	if err != nil {
		return err
	}
	fmt.Println(res.Pages > 0)
	for _, w := range res.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w.Path, w.Message)
	}
	return nil
}

// Example_program opens a folder, renders its home page and builds the site,
// with the embedded browser runtime (runtime/dist must be built).
func Example_program() {
	out, err := os.MkdirTemp("", "zenmd-program")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(out)
	folder := filepath.Join("..", "..", "examples", "showcase")
	fmt.Println(run(folder, filepath.Join(out, "site")))
	// Output:
	// showcase README.md
	// Zenmark user guide true
	// true
	// <nil>
}
