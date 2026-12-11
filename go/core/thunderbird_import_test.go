package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func mboxMessage(messageID string, subject string) string {
	return "From anna@example.com Thu Dec  3 09:00:00 2026\nFrom: Anna Ferri <anna@example.com>\nTo: me@example.com\n" +
		"Subject: " + subject + "\nDate: Thu, 03 Dec 2026 09:00:00 +0000\nMessage-ID: <" + messageID + ">\n\nHello!\n\n"
}

func makeThunderbirdProfile(t *testing.T, homeFolder string) {
	thunderbird := filepath.Join(homeFolder, ".thunderbird")
	localFolders := filepath.Join(thunderbird, "abc123.default-release/Mail/Local Folders")
	if err := os.MkdirAll(filepath.Join(localFolders, "Projects.sbd"), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, contents := range map[string]string{
		filepath.Join(thunderbird, "profiles.ini"):          "[Profile0]\nName=default-release\nIsRelative=1\nPath=abc123.default-release\nDefault=1\n",
		filepath.Join(localFolders, "Inbox"):                mboxMessage("one@example.com", "Old invoice"),
		filepath.Join(localFolders, "Inbox.msf"):            "index, not mail",
		filepath.Join(localFolders, "Trash"):                mboxMessage("gone@example.com", "Thrown away"),
		filepath.Join(localFolders, "Projects.sbd/Website"): mboxMessage("two@example.com", "Website quote"),
	} {
		if err := os.WriteFile(file, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLocalFoldersComeInAsAnArchivedAccountOnce(t *testing.T) {
	homeFolder := t.TempDir()
	makeThunderbirdProfile(t, homeFolder)
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))

	firstImport := must[int](t)(scritto.ImportFromThunderbird(homeFolder))
	secondImport := must[int](t)(scritto.ImportFromThunderbird(homeFolder))

	expectEqual(t, firstImport, 2)
	expectEqual(t, secondImport, 0)
	sidebar := must[SidebarScreen](t)(scritto.ReadSidebarScreen())
	thunderbird := sidebar.Accounts[slices.IndexFunc(sidebar.Accounts, func(account SidebarAccount) bool { return account.Name == "Thunderbird" })]
	expectEqual(t, thunderbird.IsArchived, true)
	archivedMail := InboxFilters{View: InboxViewArchivedAccount, AccountID: &thunderbird.AccountID}
	var subjects []string
	for _, row := range must[InboxScreen](t)(scritto.ReadInboxScreen(archivedMail, 0, 10)).Rows {
		subjects = append(subjects, row.Subject)
	}
	slices.Sort(subjects)
	expectEqual(t, slices.Equal(subjects, []string{"Old invoice", "Website quote"}), true)
	expectEqual(t, len(must[InboxScreen](t)(scritto.ReadInboxScreen(InboxFilters{}, 0, 10)).Rows), 0)
}

func TestWithoutThunderbirdTheImportSaysSo(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	_, err := scritto.ImportFromThunderbird(t.TempDir())
	expectEqual(t, err.Error(), "Thunderbird has no mail in Local Folders on this computer.")
}
