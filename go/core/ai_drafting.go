package core

// Draft reply: Claude Code or Codex, run once without a window, reads the conversation and
// writes the reply through Scritto's MCP tools.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// longestReplyDraft is how long Claude Code or Codex may take to draft a reply.
const longestReplyDraft = 3 * time.Minute

// AiAppToDraftReply is the app used last (Claude Code or Codex), or else the other, that is
// installed and may draft for this account; "" when there is none. It looks for the apps with
// the person's shell PATH, so call it in the background.
func (scritto *Scritto) AiAppToDraftReply(conversationID string) (string, error) {
	if isOn, err := isSettingOn(scritto.screens, "mcp"); err != nil || !isOn {
		return "", err
	}
	var accountID string
	if err := scritto.screens.QueryRow("SELECT account_id FROM messages WHERE conversation_id = ?1 LIMIT 1", conversationID).Scan(&accountID); err != nil {
		return "", err
	}
	for _, permission := range []AiPermission{"read", "draft"} {
		if allows, err := accountAllows(scritto.screens, accountID, permission); err != nil || !allows {
			return "", err
		}
	}
	apps := []string{"Claude Code", "Codex"}
	if usedLast, _ := appUsedLast(scritto.screens); usedLast != nil && *usedLast == "Codex" {
		apps = []string{"Codex", "Claude Code"}
	}
	for _, appName := range apps {
		if replyDraftCommand(context.Background(), appName, conversationID) != nil {
			return appName, nil
		}
	}
	return "", nil
}

// DraftReplyWithAiApp runs the app until it has drafted the reply through Scritto's tools, which
// puts the draft in the reply box.
func (scritto *Scritto) DraftReplyWithAiApp(ctx context.Context, conversationID string, appName string) error {
	ctx, cancel := context.WithTimeout(ctx, longestReplyDraft)
	defer cancel()
	command := replyDraftCommand(ctx, appName, conversationID)
	if command == nil {
		return fmt.Errorf("%s isn't installed any more.", appName)
	}
	output, err := command.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%s took too long to draft the reply.", appName)
	}
	if err != nil {
		reason := err.Error()
		if lines := textLines(strings.TrimSpace(string(output))); len(lines) > 0 {
			reason = lines[len(lines)-1]
		}
		return fmt.Errorf("%s couldn't draft the reply: %s", appName, reason)
	}
	return nil
}

// replyDraftCommand runs Claude Code or Codex once, without a window, to draft the reply through Scritto's tools.
// It looks for the app with the person's shell PATH, so call it off the main thread.
func replyDraftCommand(ctx context.Context, appName string, conversationID string) *exec.Cmd {
	prompt := "The person asked for a draft of their reply to an email in Scritto. " +
		"Use the scritto tools: read conversation " + conversationID + " with read_conversation, " +
		"then draft the reply with write_reply. Write it as the person, short, in the language " +
		"and tone of the conversation, and say what was done if the to-dos or notes show it. " +
		"Do nothing else."
	path := shellPath()
	var command *exec.Cmd
	switch appName {
	case "Claude Code":
		program, found := findProgram("claude", path)
		if !found {
			return nil
		}
		command = exec.CommandContext(ctx, program, "-p", prompt, "--allowedTools",
			"mcp__scritto__read_conversation,mcp__scritto__read_note,mcp__scritto__write_reply")
	case "Codex":
		program, found := findProgram("codex", path)
		if !found {
			return nil
		}
		arguments := []string{"exec", "--ephemeral", "--skip-git-repo-check"}
		// Without a person to ask, Codex would cancel the calls to Scritto's tools.
		for _, tool := range []string{"read_conversation", "read_note", "write_reply"} {
			arguments = append(arguments, "-c", "mcp_servers.scritto.tools."+tool+`.approval_mode="approve"`)
		}
		command = exec.CommandContext(ctx, program, append(arguments, prompt)...)
	default:
		return nil
	}
	command.Env = append(os.Environ(), "PATH="+path)
	command.Dir = os.TempDir()
	return command
}

// shellPath: an app opened from the Dock or Finder gets a short PATH without the folders
// claude and codex are installed in (~/.local/bin, /opt/homebrew/bin...),
// so they are looked for with the PATH the person's own shell sets up, then
// in the usual folders.
var shellPath = sync.OnceValue(func() string {
	home := os.Getenv("HOME")
	usualFolders := []string{
		filepath.Join(home, ".local/bin"),
		filepath.Join(home, ".claude/local"),
		filepath.Join(home, ".npm-global/bin"),
		filepath.Join(home, ".bun/bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
	var shellFolders []string
	for _, path := range []string{loginShellPath(), os.Getenv("PATH")} {
		if path != "" {
			shellFolders = append(shellFolders, filepath.SplitList(path)...)
		}
	}
	var folders []string
	for _, folder := range append(shellFolders, usualFolders...) {
		if folder != "" && !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return strings.Join(folders, string(os.PathListSeparator))
})

// loginShellPath is the PATH an interactive login shell has, where people set it up.
func loginShellPath() string {
	const mark = "__scritto_path__"
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	output, err := exec.Command(shell, "-ilc", `printf '\n`+mark+`%s\n' "$PATH"`).Output()
	if err != nil && len(output) == 0 {
		return ""
	}
	for _, line := range strings.Split(string(output), "\n") {
		if path, found := strings.CutPrefix(line, mark); found {
			return strings.TrimSpace(path)
		}
	}
	return ""
}

func findProgram(name string, path string) (string, bool) {
	for _, folder := range filepath.SplitList(path) {
		program := filepath.Join(folder, name)
		if info, err := os.Stat(program); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return program, true
		}
	}
	return "", false
}
