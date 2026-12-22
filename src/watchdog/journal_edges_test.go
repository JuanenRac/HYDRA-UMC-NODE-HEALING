// HYDRA-UMC-NODE-HEALING - watchdog package: journal_edges_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
//
// Edge cases and failures of the journal: line endings, rotation without backups, a broken chain
// in a rotated file and a path that is not a file.
package watchdog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrimNewlineRemovesEveryLineEnding(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"line", "line"},
		{"line\n", "line"},
		{"line\r\n", "line"},
		{"line\n\n\r\n", "line"},
		{"\n", ""},
		{"a\nb\n", "a\nb"},
	} {
		if got := string(trimNewline([]byte(c.in))); got != c.want {
			t.Fatalf("trimNewline(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestJournalWithoutBackupsDropsTheFullFileAndStartsOver(t *testing.T) {
	journal := newTestJournal(t, 1024, 0)
	payload := strings.Repeat("x", 300)
	for index := 0; index < 12; index++ {
		if err := journal.Record("log", map[string]any{"message": payload}); err != nil {
			t.Fatal(err)
		}
	}
	files := journal.Files()
	if len(files) != 1 || files[0] != journal.Path {
		t.Fatalf("without backups only the current file may exist, got %v", files)
	}
	if _, err := os.Stat(journal.Path + ".1"); !os.IsNotExist(err) {
		t.Fatalf("a backup was kept although none is allowed: %v", err)
	}
	info, err := os.Stat(journal.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 1024 {
		t.Fatalf("the file grew past its limit: %d bytes", info.Size())
	}
}

func TestVerifyJournalRefusesALineThatIsNotJSON(t *testing.T) {
	journal := newTestJournal(t, DefaultJournalMaxBytes, 2)
	if err := journal.Record("start", nil); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(journal.Path, os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("this is not json\n"); err != nil {
		t.Fatal(err)
	}
	file.Close()
	count, err := journal.VerifyJournal()
	if err == nil || !strings.Contains(err.Error(), "not valid JSON") {
		t.Fatalf("a damaged line must be reported, got count=%d err=%v", count, err)
	}
	if !strings.Contains(err.Error(), ":2:") {
		t.Fatalf("the report must name the line, got %v", err)
	}
	if count != 1 {
		t.Fatalf("only the line before the damage counts, got %d", count)
	}
}

func TestVerifyJournalIgnoresBlankLinesAndAnEmptyJournal(t *testing.T) {
	journal := newTestJournal(t, DefaultJournalMaxBytes, 1)
	if count, err := journal.VerifyJournal(); err != nil || count != 0 {
		t.Fatalf("a journal that does not exist is empty and sound, got %d %v", count, err)
	}
	if err := journal.Record("start", nil); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(journal.Path, os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("\n\r\n"); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if count, err := journal.VerifyJournal(); err != nil || count != 1 {
		t.Fatalf("blank lines are not records, got %d %v", count, err)
	}
}

func TestVerifyJournalReportsAJournalPathThatIsADirectory(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "journal.jsonl")
	if err := os.MkdirAll(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	journal, err := NewJournal(directory, DefaultJournalMaxBytes, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := journal.VerifyJournal(); err == nil {
		t.Fatal("a directory cannot be read as a journal")
	}
	if err := journal.Record("log", nil); err == nil {
		t.Fatal("a directory cannot be appended to")
	}
}

func TestJournalChainSurvivesWhenTheCurrentFileIsGoneButTheBackupRemains(t *testing.T) {
	journal := newTestJournal(t, 1024, 2)
	payload := strings.Repeat("y", 300)
	for index := 0; index < 6; index++ {
		if err := journal.Record("log", map[string]any{"message": payload}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(journal.Path); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewJournal(journal.Path, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := restarted.Record("start", nil); err != nil {
		t.Fatal(err)
	}
	if count, err := restarted.VerifyJournal(); err != nil || count == 0 {
		t.Fatalf("the chain must continue from the newest backup, got %d %v", count, err)
	}
}
