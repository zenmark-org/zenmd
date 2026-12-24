// Package pageimport turns a photo or a text file into a page (engine/page-import): it prepares the files, makes the
// request for the user's agent (engine/agents), turns the answer into a draft that follows the page template, and saves
// it. The command line (zenmd import) and the app call it.
//
// The answer of an agent is data: only Parse reads it, and it can only become a page of the template. Nothing is
// written before Save.
package pageimport
