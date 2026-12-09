// Package pagesetup is the page setup of an exported PDF: the paper, the margins, and a header and a footer.
// It parses and checks the options (`zenmd export pdf --page-size --margins --header --footer`, the export.pdf.*
// keys, the Settings form), turns lengths into points and fills in the placeholders of the header and footer.
// It is pure Go with no cgo, so the command-line-only build can check the options too; drawing the pages
// is kit/desktop's.
package pagesetup
