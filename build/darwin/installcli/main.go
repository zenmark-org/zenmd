// Command installcli links the zenmd command (and its zen alias, which stops
// working in 0.4.0) into a folder on the PATH, or removes those links. It is a
// thin main over kit/desktop/installcli, the code behind Zenmark > Install
// Command Line Tool….
//
//	go run ./build/darwin/installcli -app /Applications/Zenmark.app -dir /usr/local/bin [-uninstall]
//	go run ./build/darwin/installcli -exe bin/zenmd -dir ~/.local/bin   # a development build
package main

import (
	"io"
	"os"

	"github.com/zenmark-org/zenmd/kit/desktop/installcli"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int { return installcli.Run(args, stdout, stderr) }
