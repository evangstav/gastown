package journal

import (
	"strings"
	"testing"
	"time"
)

func TestParseTimestamp(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string // expected RFC3339 output, empty means zero
	}{
		{"RFC3339", "2026-04-01T10:30:00Z", "2026-04-01T10:30:00Z"},
		{"datetime", "2026-04-01T10:30:00", "2026-04-01T10:30:00Z"},
		{"date-minute", "2026-04-01 10:30", "2026-04-01T10:30:00Z"},
		{"date-only", "2026-04-01", "2026-04-01T00:00:00Z"},
		{"invalid", "not-a-date", ""},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseTimestamp(tt.input)
			if tt.want == "" {
				if !got.IsZero() {
					t.Errorf("parseTimestamp(%q) = %v, want zero", tt.input, got)
				}
				return
			}
			want, _ := time.Parse(time.RFC3339, tt.want)
			if !got.Equal(want) {
				t.Errorf("parseTimestamp(%q) = %v, want %v", tt.input, got, want)
			}
		})
	}
}

func TestInWindow(t *testing.T) {
	base := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	since := base
	until := base.Add(2 * time.Hour)

	tests := []struct {
		name string
		ts   time.Time
		want bool
	}{
		{"before", base.Add(-1 * time.Hour), false},
		{"at-start", base, true},
		{"in-window", base.Add(1 * time.Hour), true},
		{"at-end", until, true},
		{"after", until.Add(1 * time.Hour), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inWindow(tt.ts, since, until)
			if got != tt.want {
				t.Errorf("inWindow(%v) = %v, want %v", tt.ts, got, tt.want)
			}
		})
	}
}

func TestComputeStats(t *testing.T) {
	entries := []JournalEntry{
		{Source: "git", Type: "commit"},
		{Source: "git", Type: "commit"},
		{Source: "beads", Type: "created"},
		{Source: "beads", Type: "closed"},
		{Source: "beads", Type: "closed"},
		{Source: "townlog", Type: "spawn"},
		{Source: "townlog", Type: "done"},
		{Source: "townlog", Type: "crash"},
		{Source: "events", Type: "merged"},
		{Source: "events", Type: "merge_failed"},
		{Source: "events", Type: "sling"},
		{Source: "mail", Type: "sent"},
	}

	stats := computeStats(entries)

	if stats.Commits != 2 {
		t.Errorf("Commits = %d, want 2", stats.Commits)
	}
	if stats.BeadsCreated != 1 {
		t.Errorf("BeadsCreated = %d, want 1", stats.BeadsCreated)
	}
	if stats.BeadsClosed != 2 {
		t.Errorf("BeadsClosed = %d, want 2", stats.BeadsClosed)
	}
	if stats.Spawns != 1 {
		t.Errorf("Spawns = %d, want 1", stats.Spawns)
	}
	if stats.Completions != 1 {
		t.Errorf("Completions = %d, want 1", stats.Completions)
	}
	if stats.Crashes != 1 {
		t.Errorf("Crashes = %d, want 1", stats.Crashes)
	}
	if stats.Merges != 1 {
		t.Errorf("Merges = %d, want 1", stats.Merges)
	}
	if stats.MergeFails != 1 {
		t.Errorf("MergeFails = %d, want 1", stats.MergeFails)
	}
	if stats.MailSent != 1 {
		t.Errorf("MailSent = %d, want 1", stats.MailSent)
	}
	if stats.Events != 1 {
		t.Errorf("Events = %d, want 1 (sling)", stats.Events)
	}
}

func TestComputeStats_Empty(t *testing.T) {
	stats := computeStats(nil)
	if stats.Commits != 0 || stats.BeadsCreated != 0 {
		t.Errorf("empty stats should be all zeros, got %+v", stats)
	}
}

func TestGroupBySource(t *testing.T) {
	entries := []JournalEntry{
		{Source: "git", Summary: "a"},
		{Source: "beads", Summary: "b"},
		{Source: "git", Summary: "c"},
		{Source: "mail", Summary: "d"},
	}

	grouped := groupBySource(entries)
	if len(grouped["git"]) != 2 {
		t.Errorf("git group = %d, want 2", len(grouped["git"]))
	}
	if len(grouped["beads"]) != 1 {
		t.Errorf("beads group = %d, want 1", len(grouped["beads"]))
	}
	if len(grouped["mail"]) != 1 {
		t.Errorf("mail group = %d, want 1", len(grouped["mail"]))
	}
}

func TestFilterType(t *testing.T) {
	entries := []JournalEntry{
		{Type: "created", Summary: "a"},
		{Type: "closed", Summary: "b"},
		{Type: "created", Summary: "c"},
	}

	created := filterType(entries, "created")
	if len(created) != 2 {
		t.Errorf("filterType(created) = %d, want 2", len(created))
	}

	closed := filterType(entries, "closed")
	if len(closed) != 1 {
		t.Errorf("filterType(closed) = %d, want 1", len(closed))
	}

	none := filterType(entries, "nonexistent")
	if len(none) != 0 {
		t.Errorf("filterType(nonexistent) = %d, want 0", len(none))
	}

	empty := filterType(nil, "created")
	if len(empty) != 0 {
		t.Errorf("filterType(nil) = %d, want 0", len(empty))
	}
}

func TestLifecycleIcon(t *testing.T) {
	tests := []struct {
		eventType string
		want      string
	}{
		{"spawn", "\u25B6"},
		{"done", "\u2714"},
		{"crash", "\u2718"},
		{"kill", "\u2620"},
		{"handoff", "\u21C0"},
		{"wake", "\u23F0"},
		{"unknown", "\u2022"},
	}

	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			got := lifecycleIcon(tt.eventType)
			if got != tt.want {
				t.Errorf("lifecycleIcon(%q) = %q, want %q", tt.eventType, got, tt.want)
			}
		})
	}
}

func TestFormatMarkdown_Empty(t *testing.T) {
	j := &DailyJournal{
		Date:  "2026-04-01",
		Since: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 4, 1, 23, 59, 59, 0, time.UTC),
	}

	md := FormatMarkdown(j)
	if !strings.Contains(md, "No activity recorded") {
		t.Error("empty journal should contain 'No activity recorded'")
	}
	if !strings.Contains(md, "Gas Town Journal") {
		t.Error("should contain header")
	}
	if !strings.Contains(md, "2026-04-01") {
		t.Error("should contain date")
	}
}

func TestFormatMarkdown_WithEntries(t *testing.T) {
	ts := time.Date(2026, 4, 1, 10, 30, 0, 0, time.UTC)
	j := &DailyJournal{
		Date:  "2026-04-01",
		Since: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 4, 1, 23, 59, 59, 0, time.UTC),
		Entries: []JournalEntry{
			{Timestamp: ts, Source: "git", Type: "commit", Actor: "dev", Summary: "fix bug", ID: "abc12345", Rig: "gastown"},
			{Timestamp: ts.Add(time.Hour), Source: "townlog", Type: "spawn", Actor: "gastown/polecats/rust", Summary: "spawned for gt-123"},
			{Timestamp: ts.Add(2 * time.Hour), Source: "mail", Type: "sent", Actor: "rust", Summary: "rust → witness: HELP"},
		},
		Stats: computeStats([]JournalEntry{
			{Source: "git", Type: "commit"},
			{Source: "townlog", Type: "spawn"},
			{Source: "mail", Type: "sent"},
		}),
	}

	md := FormatMarkdown(j)

	checks := []struct {
		name    string
		content string
	}{
		{"header", "Gas Town Journal"},
		{"git-section", "## Git Commits"},
		{"commit-hash", "`abc12345`"},
		{"rig-tag", "[gastown]"},
		{"lifecycle-section", "## Agent Lifecycle"},
		{"spawn-icon", "\u25B6"},
		{"mail-section", "## Mail"},
		{"timeline", "## Timeline"},
	}

	for _, c := range checks {
		if !strings.Contains(md, c.content) {
			t.Errorf("FormatMarkdown missing %s: %q", c.name, c.content)
		}
	}
}

func TestRigMatchesFilter(t *testing.T) {
	tests := []struct {
		name   string
		agent  string
		filter string
		want   bool
	}{
		{"empty-filter", "gastown/polecats/rust", "", true},
		{"first-segment", "gastown/polecats/rust", "gastown", true},
		{"last-segment", "gastown/polecats/rust", "rust", true},
		{"middle-segment", "gastown/polecats/rust", "polecats", true},
		{"substring-reject", "gastown2/polecats/rust", "gastown", false},
		{"exact-name", "gastown", "gastown", true},
		{"no-match", "gastown/polecats/rust", "longeye", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rigMatchesFilter(tt.agent, tt.filter)
			if got != tt.want {
				t.Errorf("rigMatchesFilter(%q, %q) = %v, want %v", tt.agent, tt.filter, got, tt.want)
			}
		})
	}
}
