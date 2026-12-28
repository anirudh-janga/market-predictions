// Package plugin holds the files that teach AI agents to use the program.
package plugin

import "embed"

// Skills is a plugin with the skills alone, for starting an agent that is told separately
// how to reach the program.
//
//go:embed .claude-plugin skills
var Skills embed.FS
