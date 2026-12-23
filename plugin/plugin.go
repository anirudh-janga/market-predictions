// Package plugin holds the files that AI agents load: skills and how to start the server.
package plugin

import "embed"

// Files is the content of this directory, for unpacking next to the program's data.
//
//go:embed .claude-plugin .mcp.json plugin.json mcp_config.json skills
var Files embed.FS
