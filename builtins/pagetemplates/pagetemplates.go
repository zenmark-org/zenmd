// Package pagetemplates holds zen's built-in page templates (overview,
// tutorial, how-to, explanation, reference, api-reference, troubleshooting, term, release-notes, spec, post, recipe, lesson,
// adr, meeting and readme, the course, roadmap, week, decision, ideas and authoring pages of the learning and planner blueprints, the technique and menu pages of the cookbook, and the section-index, glossary-index, releases-index and home pages blueprints are made of): one YAML
// file each, with the layout a new page gets, its frontmatter fields and the
// skeleton it starts with. A blueprint copies the ones it names into the new
// folder's .zen/templates.
package pagetemplates

import "embed"

// FS has one <id>.yml per page template.
//
//go:embed *.yml
var FS embed.FS

// IDs lists the built-in page templates.
var IDs = []string{"overview", "tutorial", "how-to", "explanation", "reference", "api-reference", "troubleshooting", "term", "release-notes", "spec", "post", "recipe", "lesson", "adr", "meeting", "readme", "section-index", "glossary-index", "releases-index", "home", "course", "authoring", "roadmap", "ideas", "week", "decision", "technique", "menu", "project-home", "part", "bench-test", "manual"}
