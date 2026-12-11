// scritto-mcp lets Claude Code and Codex reach Scritto.
package main

import (
	"os"

	"scritto/core"
)

func main() {
	core.RunMCPBridge(os.Stdin, os.Stdout)
}
