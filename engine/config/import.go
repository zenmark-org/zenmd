package config

// import: the settings of page import (engine/page-import): keep-original, whether the photo a page was made from is
// kept in assets/originals/. The folder's .zenmd.yml wins over config.yml.
func (c *Config) parseImport(v any, warn func(string, ...any)) {
	if v == nil {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("import must be a mapping (keep-original: true)")
		return
	}
	for k, val := range m {
		if k != "keep-original" {
			warn("import.%s is not a known key (keep-original)", k)
			continue
		}
		if b, ok := val.(bool); ok {
			c.importKeep = b
		} else if val != nil {
			warn("import.keep-original must be true or false")
		}
	}
}

// ImportKeepOriginal is import.keep-original (false by default).
func (c *Config) ImportKeepOriginal() bool { return c != nil && c.importKeep }
