// ui/lint: Vale alerts in the reader (markText) and the editor (backdrop),
// with a count button and panel (renderPanel) in the reader. The editor lists
// them in the Inspector's Problems tab (ui/editor-panels).
import "./lint.css";

export { clearMarks, flash, markText, severityOf, titleOf } from "./mark";
export { issueList, renderPanel, type LintPanel } from "./panel";
export { alertRange, backdrop, type Backdrop } from "./backdrop";
