package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/steveyegge/gastown/internal/journal"
)

func TestJournalFlagRegistration(t *testing.T) {
	// Verify flags are registered on the journal command
	flags := []string{"since", "rig", "json"}
	for _, name := range flags {
		f := journalCmd.Flags().Lookup(name)
		if f == nil {
			t.Errorf("flag --%s not registered on journal command", name)
		}
	}
}

func TestJournalGroupID(t *testing.T) {
	if journalCmd.GroupID != GroupWork {
		t.Errorf("journal GroupID = %q, want %q", journalCmd.GroupID, GroupWork)
	}
}

func TestWriteJournalFile(t *testing.T) {
	tmpDir := t.TempDir()

	// Override home directory via a wrapper
	origHome := os.Getenv("HOME")
	t.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", origHome) //nolint:errcheck

	j := &journal.DailyJournal{
		Date:  "2026-04-01",
		Since: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 4, 1, 23, 59, 59, 0, time.UTC),
	}
	md := "# Test Journal\n\nSome content.\n"

	err := writeJournalFile(j, md)
	if err != nil {
		t.Fatalf("writeJournalFile() error: %v", err)
	}

	expectedPath := filepath.Join(tmpDir, ".gastown", "journals", "2026", "04", "2026-04-01.md")
	data, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("reading written file: %v", err)
	}
	if string(data) != md {
		t.Errorf("written content = %q, want %q", string(data), md)
	}
}

func TestWriteJournalFile_InvalidDate(t *testing.T) {
	j := &journal.DailyJournal{
		Date: "not-a-date",
	}
	err := writeJournalFile(j, "test")
	if err == nil {
		t.Error("writeJournalFile() with invalid date should return error")
	}
}
