package app

import (
	"strings"

	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/internal/cli"
	"github.com/zenmark-org/zenmd/kit/addons"
)

// AddonInfo is one add-on of this build as the frontend sees it (Startup.Addons).
type AddonInfo = session.AddonInfo

// addonInfos lists the add-ons this build includes, in a fixed order (by id).
func addonInfos() []AddonInfo { return addonInfosOf(addons.List()) }

// addonInfosOf is addonInfos for a list: it asks each add-on's Status, as one line.
func addonInfosOf(list []addons.Addon) []AddonInfo {
	out := make([]AddonInfo, 0, len(list))
	for _, a := range list {
		info := AddonInfo{ID: a.ID, Name: a.Name, Summary: a.Summary}
		if a.Status != nil {
			info.Status = strings.Join(strings.Fields(a.Status()), " ")
		}
		out = append(out, info)
	}
	return out
}

// BuildInfo is what this build is made of (Startup.Build): the assembly of
// apps/zenmark/app-assembly.yml and the add-ons linked in.
type BuildInfo = session.BuildInfo

// buildInfo returns the assembly with the add-ons of this build.
func buildInfo() *BuildInfo {
	b := assemblyInfo
	b.Features = activeFeatures()
	b.Addons = addonInfos()
	b.Version = cli.Version
	b.PageTemplates = append([]string(nil), pagetemplates.IDs...)
	return &b
}

// `zenmd version --verbose` prints the same.
func init() {
	cli.SetBuildInfo(func() cli.BuildInfo {
		b := assemblyInfo
		return cli.BuildInfo{App: b.App, Features: activeFeatures(), Plugins: b.Plugins, Layouts: b.Layouts, Templates: b.Templates, Dialects: b.Dialects, Theme: b.Theme}
	})
}
