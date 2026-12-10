package core

import (
	"archive/zip"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAnAttachmentIsSavedBesideOthersOfTheSameName(t *testing.T) {
	folder := t.TempDir()
	os.WriteFile(filepath.Join(folder, "report.pdf"), []byte("old"), 0o644)
	expectEqual(t, freePath(folder, "report.pdf"), filepath.Join(folder, "report (2).pdf"))
	os.WriteFile(filepath.Join(folder, "report (2).pdf"), []byte("new"), 0o644)
	saved, found := sameFileIn(folder, "report.pdf", []byte("new"))
	expectEqual(t, saved, filepath.Join(folder, "report (2).pdf"))
	expectEqual(t, found, true)
	_, found = sameFileIn(folder, "report.pdf", []byte("other"))
	expectEqual(t, found, false)
	expectEqual(t, safeFileName("../a/b:c.pdf"), "-a-b-c.pdf")
}

func TestAllAttachmentsGoInOneZipNamedAfterTheSubject(t *testing.T) {
	folder := t.TempDir()
	database := must[*sql.DB](t)(openDatabase(filepath.Join(t.TempDir(), "bare.sqlite")))
	defer database.Close()
	mustExec(t, database, "CREATE TABLE messages (id TEXT, raw_message_file TEXT)")
	mustExec(t, database, "INSERT INTO messages VALUES ('m', 'm.eml')")
	email := "From: a@example.com\r\nSubject: Quotes\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nHi\r\n" +
		"--b\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nPDF1\r\n" +
		"--b\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nPDF2\r\n--b--\r\n"
	os.WriteFile(filepath.Join(folder, "m.eml"), []byte(email), 0o644)

	zipPath := must[string](t)(saveAttachmentsAsZip(database, folder, "m", folder))

	expectEqual(t, zipPath, filepath.Join(folder, "Quotes.zip"))
	archive := must[*zip.ReadCloser](t)(zip.OpenReader(zipPath))
	defer archive.Close()
	var names []string
	for _, file := range archive.File {
		names = append(names, file.Name)
	}
	slices.Sort(names)
	expectStrings(t, names, "a (2).pdf", "a.pdf")
}
