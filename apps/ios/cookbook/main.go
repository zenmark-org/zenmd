// Command cookbook is the engine of the Cookbook iPhone and iPad app (specs/kit/ios), built as a C archive by
// apps/ios/build.sh from what app-assembly.yml lists.
package main

import (
	"github.com/zenmark-org/zenmd/kit/ios/bridge"
	"github.com/zenmark-org/zenmd/kit/ios/bridge/capi"
)

func init() {
	capi.Register(bridge.Config{Info: assemblyInfo, Plugins: assemblyPlugins, Layouts: assemblyLayouts, Dialects: assemblyDialects})
}

// The package is built as a C archive; main never runs there.
func main() {}
