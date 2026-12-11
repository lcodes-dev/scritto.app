package core

// Claude Code and Codex on this computer: what they may do with each
// account's mail, which of them connected, and what they made, which the
// person can review or undo for 30 days. They never send mail.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const keepActivityForSeconds = 30 * 86_400

type ClaudeCodeAndCodexScreen struct {
	// IsOn: the MCP server is switched on.
	IsOn bool `json:"isOn"`
	// OnSinceLabel is "on since 09:12"; empty while off.
	OnSinceLabel string `json:"onSinceLabel"`
	// ServerProblem is why the switched-on server isn't listening, like its port being taken.
	ServerProblem        string               `json:"serverProblem"`
	Apps                 []AiAppRow           `json:"apps"`
	SameForEveryAccount  bool                 `json:"sameForEveryAccount"`
	CanReadTodosAndNotes bool                 `json:"canReadTodosAndNotes"`
	Accounts             []AccountPermissions `json:"accounts"`
	// Activity is "Today", "Yesterday", ... newest first.
	Activity []ActivityGroup `json:"activity"`
}

type AiAppRow struct {
	// Name is "Claude Code" or "Codex".
	Name string `json:"name"`
	// Detail is "Last used 11:26 · 12 actions today", or "Not set up yet".
	Detail string `json:"detail"`
	// SetupCommand is what to run in a terminal to set it up.
	SetupCommand string `json:"setupCommand"`
}

type AccountPermissions struct {
	AccountID    string `json:"accountId"`
	EmailAddress string `json:"emailAddress"`
	Color        string `json:"color"`
	IsArchived   bool   `json:"isArchived"`
	CanRead      bool   `json:"canRead"`
	CanDraft     bool   `json:"canDraft"`
	CanPlan      bool   `json:"canPlan"`
}

type ActivityGroup struct {
	Title string        `json:"title"`
	Rows  []ActivityRow `json:"rows"`
}

type ActivityRow struct {
	ActivityID string `json:"activityId"`
	Summary    string `json:"summary"`
	// Detail is "Claude Code · 11:26 · Re: Q4 budget", or "... · undone by you".
	Detail string `json:"detail"`
	// MadeKind is "draft", "todo" or "note".
	MadeKind string `json:"madeKind"`
	MadeID   string `json:"madeId"`
	// ConversationID is set for a reply: Review opens the conversation.
	ConversationID *string `json:"conversationId"`
	IsUndone       bool    `json:"isUndone"`
	// StillExists: still there to review and undo; a draft that was sent is not.
	StillExists bool `json:"stillExists"`
}

// AiPermission is "read", "draft" or "plan".
type AiPermission string

// allowedAtFirst is what an account allows before the person chose: reading and drafting,
// so connecting Claude Code or Codex is enough for Draft reply.
func (permission AiPermission) allowedAtFirst() bool {
	return permission != "plan"
}

func (permission AiPermission) column() string {
	return "can_" + string(permission)
}

func (permission AiPermission) isKnown() bool {
	return permission == "read" || permission == "draft" || permission == "plan"
}

// appLabel is the name an app shows under: Claude Code and Codex by theirs, others as they call themselves.
func appLabel(clientName string) string {
	lowercase := strings.ToLower(clientName)
	switch {
	case strings.Contains(lowercase, "claude"):
		return "Claude Code"
	case strings.Contains(lowercase, "codex"):
		return "Codex"
	case clientName == "":
		return "An AI app"
	}
	return clientName
}

// MCPKeyFileLocation is where the MCP server's port and key are kept for scritto-mcp to read.
func MCPKeyFileLocation() (string, bool) {
	home := os.Getenv("HOME")
	if home == "" {
		return "", false
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library/Application Support/Scritto/mcp.json"), true
	}
	configFolder := os.Getenv("XDG_CONFIG_HOME")
	if configFolder == "" {
		configFolder = filepath.Join(home, ".config")
	}
	return filepath.Join(configFolder, "scritto/mcp.json"), true
}

func setupCommand(tool string) string {
	bridge := mcpBridgePath()
	if strings.Contains(bridge, " ") {
		bridge = `"` + bridge + `"`
	}
	return tool + " mcp add scritto -- " + bridge
}

func readClaudeCodeAndCodexScreen(runner sqlRunner, onSince *int64, serverProblem string, now time.Time) (ClaudeCodeAndCodexScreen, error) {
	screen := ClaudeCodeAndCodexScreen{ServerProblem: serverProblem}
	var err error
	if screen.IsOn, err = isSettingOn(runner, "mcp"); err != nil {
		return screen, err
	}
	screen.Apps = []AiAppRow{}
	for _, app := range [][2]string{{"Claude Code", "claude"}, {"Codex", "codex"}} {
		row, err := readAppRow(runner, app[0], app[1], now)
		if err != nil {
			return screen, err
		}
		screen.Apps = append(screen.Apps, row)
	}
	if onSince != nil && screen.IsOn {
		screen.OnSinceLabel = "on since " + shortTimeLabel(*onSince, now)
	}
	if !screen.IsOn {
		screen.ServerProblem = ""
	}
	if screen.SameForEveryAccount, err = isSettingOn(runner, "ai_same_for_every_account"); err != nil {
		return screen, err
	}
	if screen.CanReadTodosAndNotes, err = isSettingOn(runner, "ai_read_plans"); err != nil {
		return screen, err
	}
	if screen.Accounts, err = readAccountPermissions(runner); err != nil {
		return screen, err
	}
	screen.Activity, err = readActivity(runner, now)
	return screen, err
}

func readAppRow(runner sqlRunner, name string, tool string, now time.Time) (AiAppRow, error) {
	var lastUsedAt sql.NullInt64
	if err := runner.QueryRow("SELECT max(last_used_at) FROM ai_apps WHERE lower(name) LIKE ?1", "%"+tool+"%").Scan(&lastUsedAt); err != nil {
		return AiAppRow{}, err
	}
	startOfToday := dayStart(dateOf(now), now.Location())
	var actionsToday int
	if err := runner.QueryRow("SELECT count(*) FROM ai_activity WHERE app_name = ?1 AND happened_at >= ?2", name, startOfToday).Scan(&actionsToday); err != nil {
		return AiAppRow{}, err
	}
	detail := "Not set up yet"
	if lastUsedAt.Valid {
		actions := ""
		switch actionsToday {
		case 0:
		case 1:
			actions = " · 1 action today"
		default:
			actions = fmt.Sprintf(" · %d actions today", actionsToday)
		}
		detail = "Last used " + shortTimeLabel(lastUsedAt.Int64, now) + actions
	}
	return AiAppRow{Name: name, Detail: detail, SetupCommand: setupCommand(tool)}, nil
}

func readAccountPermissions(runner sqlRunner) ([]AccountPermissions, error) {
	return queryAll(runner, func(rows *sql.Rows) (AccountPermissions, error) {
		var account AccountPermissions
		err := rows.Scan(&account.AccountID, &account.EmailAddress, &account.Color, &account.IsArchived,
			&account.CanRead, &account.CanDraft, &account.CanPlan)
		return account, err
	}, `SELECT accounts.id, accounts.email_address, accounts.color, accounts.archived_at IS NOT NULL,
                coalesce(can_read, 1), coalesce(can_draft, 1), coalesce(can_plan, 0)
         FROM accounts LEFT JOIN ai_permissions ON ai_permissions.account_id = accounts.id
         ORDER BY accounts.created_at`)
}

// setAiPermission: with "Same for every account" on, the change is made on every account.
func setAiPermission(runner sqlRunner, accountID string, permission AiPermission, isAllowed bool) error {
	if !permission.isKnown() {
		return fmt.Errorf("unknown permission %q", permission)
	}
	accountIDs := []string{accountID}
	sameForEveryAccount, err := isSettingOn(runner, "ai_same_for_every_account")
	if err != nil {
		return err
	}
	if sameForEveryAccount {
		if accountIDs, err = queryStrings(runner, "SELECT id FROM accounts"); err != nil {
			return err
		}
	}
	for _, accountID := range accountIDs {
		if _, err := runner.Exec("INSERT OR IGNORE INTO ai_permissions (account_id, can_read, can_draft, can_plan) VALUES (?1, 1, 1, 0)", accountID); err != nil {
			return err
		}
		if _, err := runner.Exec("UPDATE ai_permissions SET "+permission.column()+" = ?2 WHERE account_id = ?1", accountID, isAllowed); err != nil {
			return err
		}
	}
	return nil
}

// setSameForEveryAccount: switching it on gives every account the first account's permissions.
func setSameForEveryAccount(runner sqlRunner, isOn bool) error {
	value := "off"
	if isOn {
		value = "on"
	}
	if err := saveSettingText(runner, "ai_same_for_every_account", value); err != nil || !isOn {
		return err
	}
	_, err := runner.Exec(`INSERT INTO ai_permissions (account_id, can_read, can_draft, can_plan)
             SELECT accounts.id, coalesce(first.can_read, 1), coalesce(first.can_draft, 1), coalesce(first.can_plan, 0)
             FROM accounts LEFT JOIN (
                 SELECT ai_permissions.* FROM accounts JOIN ai_permissions ON ai_permissions.account_id = accounts.id
                 ORDER BY accounts.created_at LIMIT 1
             ) AS first
             WHERE true
             ON CONFLICT (account_id) DO UPDATE SET
                 can_read = excluded.can_read, can_draft = excluded.can_draft, can_plan = excluded.can_plan`)
	return err
}

func accountAllows(runner sqlRunner, accountID string, permission AiPermission) (bool, error) {
	var allowed bool
	found, err := queryOptional(runner, "SELECT "+permission.column()+" FROM ai_permissions WHERE account_id = ?1", []any{accountID}, &allowed)
	if err != nil || !found {
		return permission.allowedAtFirst(), err
	}
	return allowed, nil
}

// accountsThatAllow are the accounts that allow it, oldest first.
func accountsThatAllow(runner sqlRunner, permission AiPermission) ([]string, error) {
	allowedAtFirst := 0
	if permission.allowedAtFirst() {
		allowedAtFirst = 1
	}
	return queryStrings(runner, fmt.Sprintf(`SELECT accounts.id FROM accounts LEFT JOIN ai_permissions ON ai_permissions.account_id = accounts.id
         WHERE coalesce(ai_permissions.%s, %d) ORDER BY accounts.created_at`, permission.column(), allowedAtFirst))
}

func recordAppUsed(runner sqlRunner, clientName string, now time.Time) error {
	_, err := runner.Exec(`INSERT INTO ai_apps (name, last_used_at) VALUES (?1, ?2)
         ON CONFLICT (name) DO UPDATE SET last_used_at = ?2`, clientName, now.Unix())
	return err
}

// appUsedLast is the app to ask for a reply draft: the one used last.
func appUsedLast(runner sqlRunner) (*string, error) {
	var clientName string
	found, err := queryOptional(runner, "SELECT name FROM ai_apps ORDER BY last_used_at DESC LIMIT 1", nil, &clientName)
	if err != nil || !found {
		return nil, err
	}
	label := appLabel(clientName)
	return &label, nil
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

type madeByAnApp struct {
	appName        string
	summary        string
	about          string
	madeKind       string
	madeID         string
	conversationID *string
}

// logActivity also forgets what is older than 30 days.
func logActivity(runner sqlRunner, made madeByAnApp, now time.Time) error {
	nowSeconds := now.Unix()
	if _, err := runner.Exec("DELETE FROM ai_activity WHERE happened_at < ?1", nowSeconds-keepActivityForSeconds); err != nil {
		return err
	}
	_, err := runner.Exec(`INSERT INTO ai_activity (id, app_name, happened_at, summary, about, made_kind, made_id, conversation_id)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)`,
		newUlid(), made.appName, nowSeconds, made.summary, made.about, made.madeKind, made.madeID, made.conversationID)
	return err
}

func readActivity(runner sqlRunner, now time.Time) ([]ActivityGroup, error) {
	type titledRow struct {
		title string
		row   ActivityRow
	}
	rows, err := queryAll(runner, func(rows *sql.Rows) (titledRow, error) {
		var row ActivityRow
		var appName, about string
		var happenedAt int64
		var conversationID sql.NullString
		if err := rows.Scan(&row.ActivityID, &appName, &happenedAt, &row.Summary, &about, &row.MadeKind, &row.MadeID,
			&conversationID, &row.IsUndone, &row.StillExists); err != nil {
			return titledRow{}, err
		}
		if conversationID.Valid {
			row.ConversationID = &conversationID.String
		}
		row.Detail = appName + " · " + localTime(happenedAt, now).Format("15:04")
		if row.IsUndone {
			row.Detail += " · undone by you"
		} else if about != "" {
			row.Detail += " · " + about
		}
		return titledRow{title: daySectionLabel(happenedAt, now), row: row}, nil
	}, `SELECT id, app_name, happened_at, summary, about, made_kind, made_id, conversation_id,
                undone_at IS NOT NULL,
                CASE made_kind
                    WHEN 'draft' THEN EXISTS (SELECT 1 FROM drafts WHERE drafts.id = made_id AND send_at IS NULL)
                    WHEN 'todo' THEN EXISTS (SELECT 1 FROM todos WHERE todos.id = made_id AND deleted_at IS NULL)
                    ELSE EXISTS (SELECT 1 FROM notes WHERE notes.id = made_id AND deleted_at IS NULL)
                END
         FROM ai_activity WHERE happened_at >= ?1 ORDER BY happened_at DESC`, now.Unix()-keepActivityForSeconds)
	if err != nil {
		return nil, err
	}
	groups := []ActivityGroup{}
	for _, titled := range rows {
		if last := len(groups) - 1; last >= 0 && groups[last].Title == titled.title {
			groups[last].Rows = append(groups[last].Rows, titled.row)
		} else {
			groups = append(groups, ActivityGroup{Title: titled.title, Rows: []ActivityRow{titled.row}})
		}
	}
	return groups, nil
}

// markActivityUndone returns what the activity made, so it can be deleted, and marks it undone.
func markActivityUndone(runner sqlRunner, activityID string, now time.Time) (madeKind string, madeID string, err error) {
	if err = runner.QueryRow("SELECT made_kind, made_id FROM ai_activity WHERE id = ?1", activityID).Scan(&madeKind, &madeID); err != nil {
		return
	}
	_, err = runner.Exec("UPDATE ai_activity SET undone_at = ?2 WHERE id = ?1", activityID, now.Unix())
	return
}

// forgetApps disconnects: the server stops and both apps are forgotten; what they made stays.
func forgetApps(runner sqlRunner) error {
	if err := saveSettingText(runner, "mcp", "off"); err != nil {
		return err
	}
	if _, err := runner.Exec("DELETE FROM settings WHERE name = 'mcp_key'"); err != nil {
		return err
	}
	_, err := runner.Exec("DELETE FROM ai_apps")
	return err
}
