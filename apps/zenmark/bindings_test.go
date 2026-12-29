package app

import (
	"reflect"
	"sort"
	"testing"
)

// serviceMethods are the methods the frontend calls through the generated
// bindings (frontend/bindings/.../zen.ts). Names and JSON payloads are a
// contract: moving the engine out of this package must not change them.
var serviceMethods = []string{
	"BuildOptions", "BuildWebsite", "CancelBuild", "CancelOpen", "Checks", "CloseFolder", "CreatePage", "CreatePageFrom", "PageTemplateFor", "PickImport", "ImportTemplateFor", "ImportPrompt", "ImportAllow", "StartImport", "ImportDraft", "ImportName", "SaveImport", "CancelImport", "AddImportFiles", "SetImportRoles", "FixImport", "CreateSite", "DialectHint", "Dialects", "DismissDialectHint", "ExportPDF", "GlossaryFolders", "OpenExport", "PDFDefaults", "PDFExportFailed", "PickPDFFile", "PreviewPDF", "RunPDFExport", "SavePDFDefaults",
	"LayoutStorageGet", "LayoutStorageKeys", "LayoutStorageSet", "LayoutTrust", "Layouts", "Lint", "Logs",
	"NewTerm", "OpenBuiltSite", "OpenConfig", "OpenEditor", "OpenExternal", "Page", "PageInfo", "PickBuildFolder",
	"PickFolder", "PickSiteFolder", "PluginCancel", "PluginInvoke", "PluginStorageGet",
	"PluginStorageKeys", "PluginStorageSet", "PluginStream", "PluginTrust", "Plugins", "Preview",
	"PrintPage", "PrintSite", "PrintWindow", "Reload", "ReorderNav", "RevealBuiltSite", "RevealExport", "RevealInFinder", "RevealTemplates", "Save", "SaveBuildDefaults", "SetCheck", "SetDialect",
	"SetNavHidden", "SiteTemplates", "Source", "Startup", "SuggestPageName", "TemplatesDir",
	"BlueprintTree", "CopyPageTemplate", "OpenPageTemplate", "NewBlueprint", "SaveBlueprint", "CheckBlueprint", "AddSection", "PageTemplates", "RevealPageTemplates", "UpdateTemplate",
	"OpenEnclosingFolder",                    // app/single-file
	"FileTree",                               // ui/files-view
	"StructureErrors",                        // the sidebar's structure error mark
	"Search",                                 // ui/folder-search
	"SelectionInfo", "AddWord", "RemoveWord", // ui/selection-menu
	"Agents", "AgentPrompt", "AllowAgent", "AskAgent", "CancelAgent", "ForgetAgent", "SetDefaultAgent", // ui/selection-menu, phase 2
	"AssistCheck",                                           // ui/selection-menu, phase 2f
	"ShareSelection",                                        // ui/selection-menu, phase 3
	"Themes", "ThemeTrust", "PickThemeFile", "PreviewTheme", // engine/export-theme
	"CatalogCheck", "CatalogItems", "CatalogInstall", "CatalogUpdate", "CatalogUseNew", "CatalogKeepMine", "CatalogDiff", "CatalogSources", "CatalogSetSource", // engine/template-catalog, phase 3
}

func TestServiceMethodsUnchanged(t *testing.T) {
	typ := reflect.TypeOf(&Zen{})
	var got []string
	for i := 0; i < typ.NumMethod(); i++ {
		got = append(got, typ.Method(i).Name)
	}
	want := append([]string(nil), serviceMethods...)
	sort.Strings(want)
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the exported methods of Zen changed:\n got %v\nwant %v", got, want)
	}
}
