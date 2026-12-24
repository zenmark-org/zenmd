// @zenmd/kit: the shared desktop UI for apps built on zenmd. The window frame, the store and history,
// theme and keys, the opening loader, the sidebar, the page view, the editor, the lint UI, the print
// preview and the Settings frame. It imports @zenmd/runtime and its own files only
// (kit/ui/test/boundary.test.ts); an app gives it a KitHost.
export { AGENT_NOT_ALLOWED, hasAddon, hasFeature } from "./host";
export type {
  AddonInfo, AgentInfo, AgentOutput, AgentRequest, AgentTurn, Alert, AssistCheck, BuildInfo, CheckInfo, Crumb, DialectInfo, Draft, FileNode, FileTree, KitHost, SearchMatch, SearchOptions, SearchPage, SearchResult, LayoutSource, LintResult, LogEntry, LogLevel, NavNode, NewTermResult, OpenProgress, Page, PageInfo, PageLayoutRef, PluginStreamEvent, SelectionInfo, Workspace,
} from "./host";
export { button, el, iconButton, logo } from "./shell/dom";
export { keyLabel, platform, setPlatform, usesCtrl, type Platform } from "./shell/platform";
export { icon, type IconName } from "./shell/icons";
export { copyText } from "./shell/clipboard";
export { createHistory, type Entry, type History } from "./shell/history";
export { closeWindowKey, reloadKey, shellAction, zoomKey, type ShellAction } from "./shell/keys";
export { createLayout, type Layout, type LayoutHandlers } from "./shell/layout";
export { createSidePanel, createSidePanelHost, type SidePanel, type SidePanelHost, type SidePanelOptions } from "./shell/sidepanel";
export { createOpening, type Opening, type OpeningOptions } from "./shell/opening";
export { installConsoleCapture, type ConsoleCapture } from "./shell/console";
export { developerEnabled, developerKey, followDeveloper, setDeveloperEnabled } from "./shell/developer";
export { applyAppTheme, buildSection } from "./shell/addons";
export { A11Y_DEFAULTS, ZOOM_STEPS, applyAccessibility, followAccessibility, reducedMotion, resetAccessibility, setAccessibility, stepZoom, storedAccessibility, zoomStep, type Accessibility } from "./shell/a11y";
export { accessibilitySection, appearanceSection, createSettingsFrame, developerSection, reloadSettings, segment, a11yRow, type SettingsItem, type SettingsSection, type SettingsView } from "./shell/settings";
export { catalogDate, createCatalog, GROUP_AVAILABLE, GROUP_INSTALLED, GROUP_SOURCES, unreachableText, type Catalog, type CatalogApi, type CatalogChange, type CatalogItem, type CatalogResult, type CatalogSource, type CatalogSourceEdit } from "./shell/catalog";
export { DROP_ACTIVE_CLASS, DROP_TARGET_ATTR, installFileDrop } from "./shell/filedrop";
export { createStore } from "./shell/store";
export { FOLDER_ONLY_TIP, fileName, isSingle, mountSingleSidebar, outlineOf, windowTitle, type OutlineItem } from "./shell/single";
export { applyTheme, followTheme, setTheme, storedTheme, THEME_KEY, type Theme } from "./shell/theme";
export { FEATURE_IDS, type AppState, type Ctx, type Feature, type FeatureId, type Slots, type Store } from "./shell/types";
export { navFeature } from "./nav";
export { AGENT_BUTTON, AGENT_PANEL, agentSession, confirmAgentUse, createAgentPanel, MAX_AGENT_TEXT, mountSelectionMenu, OPEN_AGENT_SETTINGS, selectionEntries, SELECTION_WAIT, type AgentPanel, type AgentSession, type PageFollower, type SelectionMenu, type SelectionMenuOptions } from "./selection";
export { SEARCH_OPEN } from "./nav/search";
export { FIND_ON_PAGE } from "./page";
export { handleLinkClick, mountPage, pageFeature, pageHooks } from "./page";
export { editorFeature, CONFIG_PREFIX, isConfigPath } from "./editor";
export { mountPreview, type PreviewApi, type PreviewOptions } from "./print/preview";
export { clearMarks, flash, issueList, markText, renderPanel, type LintPanel } from "./lint";
export { bindFind, createFind, domFinder, findInText, findSpans, textareaFinder, type Find, type FindApi, type FindEvents, type Finder } from "./find";
export { createInspector, INSPECTOR_CONSOLE, inspectorKey, pageStats, type Inspector, type InspectorOptions, type InspectorPanel, type PageStats } from "./inspector";
export { confirmDialog } from "./nav/menu";
export { showStatus } from "./selection/status";
