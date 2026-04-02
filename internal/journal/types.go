package journal

import "time"

// JournalEntry represents a single activity entry in the journal.
type JournalEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"` // "git", "beads", "townlog", "events", "mail", "agentlog"
	Type      string    `json:"type"`   // source-specific event type
	Actor     string    `json:"actor"`
	Summary   string    `json:"summary"`
	Details   string    `json:"details,omitempty"`
	ID        string    `json:"id,omitempty"`
	Rig       string    `json:"rig,omitempty"`
}

// DailyJournal holds all entries for a single day.
type DailyJournal struct {
	Date    string         `json:"date"`    // YYYY-MM-DD
	Since   time.Time      `json:"since"`   // start of collection window
	Until   time.Time      `json:"until"`   // end of collection window
	Entries []JournalEntry `json:"entries"`

	// Aggregated counts by source
	Stats JournalStats `json:"stats"`
}

// JournalStats holds summary counts for the journal.
type JournalStats struct {
	Commits      int `json:"commits"`
	BeadsCreated int `json:"beads_created"`
	BeadsClosed  int `json:"beads_closed"`
	Spawns       int `json:"spawns"`
	Completions  int `json:"completions"`
	Crashes      int `json:"crashes"`
	Merges       int `json:"merges"`
	MergeFails   int `json:"merge_fails"`
	MailSent     int `json:"mail_sent"`
	Events       int `json:"events"`
}

// CollectOptions controls what data the collector gathers.
type CollectOptions struct {
	TownRoot string
	Since    time.Time
	Until    time.Time
	Rig      string // filter to a single rig (empty = all)
}
