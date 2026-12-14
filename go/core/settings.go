package core

// The person's choices: switches, the look, and the Settings page.

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"slices"
)

type settingSwitchInfo struct{ setting, name, detail string }

// settingSwitches are (setting name, name shown, what it allows).
var settingSwitches = []settingSwitchInfo{
	{"notifications", "Notifications", "New mail in your inbox, reminders, to-dos and events that are due"},
	{"hold_new_senders", "Hold mail from new senders for review", "Allow or block first-time senders before they reach the inbox"},
	{"mcp", "On this computer", "Claude Code and Codex can use Scritto, as far as allowed for each account"},
	{"ai_read_plans", "Read to-dos and notes", "Shared across all accounts, with the calendar"},
	{"calendar_todos", "To-dos with a date", "Shown in the calendar on their day"},
	{"calendar_reminders", "Reminders", "Shown in the calendar at their time"},
	{"meeting_notes_on_join", "Take notes for every call I join", "Join opens a note for the call, without asking first"},
	{"find_meetings_in_mail", "Find meetings in mail", "Invitations in emails show in Calendar and on Today, to add with one press"},
}

// Themes are the looks the app comes in; the first is the one it starts with.
var Themes = []string{"paper", "night", "sage", "harbour", "clay", "lilac"}

// AppIcons are the app's icons in the Dock or app list; the first is the one it starts with: the
// theme's own, light or dark.
var AppIcons = []string{"theme", "paper", "plum", "green"}

// Appearances are light or dark: "auto" follows the system.
var Appearances = []string{"auto", "light", "dark"}

// onAtFirst are on until the person switches them off; every other switch starts off.
var onAtFirst = []string{"find_meetings_in_mail", "notifications", "hold_new_senders", "calendar_todos", "calendar_reminders"}

type SettingsScreen struct {
	Switches []SettingSwitch `json:"switches"`
	// BlockedSenders are blocked addresses, and "@domain" for blocked domains.
	BlockedSenders []string `json:"blockedSenders"`
	RuleCount      int      `json:"ruleCount"`
	// BundleModelStatus is what the on-device model that sorts newsletters and notifications is doing.
	BundleModelStatus string `json:"bundleModelStatus"`
	Theme             string `json:"theme"`
	Appearance        string `json:"appearance"`
	AppIcon           string `json:"appIcon"`
}

type SettingSwitch struct {
	Setting string `json:"setting"`
	Name    string `json:"name"`
	Detail  string `json:"detail"`
	IsOn    bool   `json:"isOn"`
}

func readSettingsScreen(runner sqlRunner) (SettingsScreen, error) {
	screen := SettingsScreen{}
	for _, item := range settingSwitches {
		isOn, err := isSettingOn(runner, item.setting)
		if err != nil {
			return screen, err
		}
		screen.Switches = append(screen.Switches, SettingSwitch{Setting: item.setting, Name: item.name, Detail: item.detail, IsOn: isOn})
	}
	blocked, err := queryStrings(runner, "SELECT sender_or_domain FROM sender_decisions WHERE decision = 'blocked' ORDER BY sender_or_domain")
	if err != nil {
		return screen, err
	}
	screen.BlockedSenders = append([]string{}, blocked...)
	if err := runner.QueryRow("SELECT count(*) FROM rules").Scan(&screen.RuleCount); err != nil {
		return screen, err
	}
	theme, _, err := readSettingText(runner, "theme")
	if err != nil {
		return screen, err
	}
	if !slices.Contains(Themes, theme) {
		theme = Themes[0]
	}
	screen.Theme = theme
	appearance, found, err := readSettingText(runner, "appearance")
	if err != nil {
		return screen, err
	}
	if !found {
		appearance = Appearances[0]
	}
	screen.Appearance = appearance
	appIcon, found, err := readSettingText(runner, "app_icon")
	if err != nil {
		return screen, err
	}
	if !found {
		appIcon = AppIcons[0]
	}
	screen.AppIcon = appIcon
	return screen, nil
}

func isSettingOn(runner sqlRunner, setting string) (bool, error) {
	value, found, err := readSettingText(runner, setting)
	if err != nil {
		return false, err
	}
	if !found {
		return slices.Contains(onAtFirst, setting), nil
	}
	return value == "on", nil
}

// switchSetting: switching the MCP server on gives it a new key, so an old one stops working.
func switchSetting(runner sqlRunner, setting string, isOn bool) error {
	if !slices.ContainsFunc(settingSwitches, func(item settingSwitchInfo) bool { return item.setting == setting }) {
		return fmt.Errorf("There is no setting called %s.", setting)
	}
	value := "off"
	if isOn {
		value = "on"
	}
	if err := saveSettingText(runner, setting, value); err != nil {
		return err
	}
	if setting == "mcp" && isOn {
		randomBytes := make([]byte, 24)
		rand.Read(randomBytes)
		return saveSettingText(runner, "mcp_key", base64.RawURLEncoding.EncodeToString(randomBytes))
	}
	return nil
}

func chooseLook(runner sqlRunner, theme string, appearance string) error {
	if !slices.Contains(Themes, theme) {
		return fmt.Errorf("There is no theme called %s.", theme)
	}
	if !slices.Contains(Appearances, appearance) {
		return fmt.Errorf("There is no appearance called %s.", appearance)
	}
	if err := saveSettingText(runner, "theme", theme); err != nil {
		return err
	}
	return saveSettingText(runner, "appearance", appearance)
}

func chooseAppIcon(runner sqlRunner, appIcon string) error {
	if !slices.Contains(AppIcons, appIcon) {
		return fmt.Errorf("There is no app icon called %s.", appIcon)
	}
	return saveSettingText(runner, "app_icon", appIcon)
}

func readSettingText(runner sqlRunner, name string) (string, bool, error) {
	var value sql.NullString
	found, err := queryOptional(runner, "SELECT value FROM settings WHERE name = ?1", []any{name}, &value)
	return value.String, found && value.Valid, err
}

func saveSettingText(runner sqlRunner, name string, value string) error {
	_, err := runner.Exec("INSERT INTO settings (name, value) VALUES (?1, ?2) ON CONFLICT (name) DO UPDATE SET value = ?2", name, value)
	return err
}
