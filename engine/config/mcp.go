package config

// parseMCP reads mcp: of a folder's settings (engine/mcp-add-page): add, whether zenmd mcp may add pages.
func (c *Config) parseMCP(v any, warn func(string, ...any)) {
	if v == nil {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("mcp must be a mapping (add: true)")
		return
	}
	for k, val := range m {
		if k != "add" {
			warn("mcp.%s is not a known key (add)", k)
			continue
		}
		if b, ok := val.(bool); ok {
			c.mcpAdd = b
		} else if val != nil {
			warn("mcp.add must be true or false")
		}
	}
}

// MCPAdd is mcp.add (false by default).
func (c *Config) MCPAdd() bool { return c != nil && c.mcpAdd }
