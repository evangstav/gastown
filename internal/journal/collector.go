package journal

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/steveyegge/gastown/internal/beads"
	"github.com/steveyegge/gastown/internal/config"
	"github.com/steveyegge/gastown/internal/events"
	"github.com/steveyegge/gastown/internal/git"
	"github.com/steveyegge/gastown/internal/rig"
	"github.com/steveyegge/gastown/internal/townlog"
)

// Collect gathers activity from all data sources and returns a DailyJournal.
func Collect(opts CollectOptions) (*DailyJournal, error) {
	journal := &DailyJournal{
		Date:  opts.Since.Format("2006-01-02"),
		Since: opts.Since,
		Until: opts.Until,
	}

	// Discover rigs once, pass to sub-collectors (#4)
	rigs, err := discoverRigs(opts.TownRoot)
	if err != nil {
		rigs = nil // non-fatal, sub-collectors will just produce no entries
	}

	// Collect from all sources, logging warnings for non-fatal errors
	var warnings []string

	gitEntries, err := collectGitCommits(opts, rigs)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("git: %v", err))
	}
	journal.Entries = append(journal.Entries, gitEntries...)

	beadsEntries, err := collectBeadsActivity(opts, rigs)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("beads: %v", err))
	}
	journal.Entries = append(journal.Entries, beadsEntries...)

	townlogEntries, err := collectTownlogEvents(opts)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("townlog: %v", err))
	}
	journal.Entries = append(journal.Entries, townlogEntries...)

	// Collect feed events and mail in a single pass over .events.jsonl (#7)
	feedEntries, mailEntries, err := collectEventsAndMail(opts)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("events: %v", err))
	}
	journal.Entries = append(journal.Entries, feedEntries...)
	journal.Entries = append(journal.Entries, mailEntries...)

	// Print warnings to stderr
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", w)
	}

	// Sort by timestamp (oldest first for a journal/narrative order)
	sort.Slice(journal.Entries, func(i, j int) bool {
		return journal.Entries[i].Timestamp.Before(journal.Entries[j].Timestamp)
	})

	// Compute stats
	journal.Stats = computeStats(journal.Entries)

	return journal, nil
}

func computeStats(entries []JournalEntry) JournalStats {
	var s JournalStats
	for _, e := range entries {
		switch {
		case e.Source == "git":
			s.Commits++
		case e.Source == "beads" && e.Type == "created":
			s.BeadsCreated++
		case e.Source == "beads" && e.Type == "closed":
			s.BeadsClosed++
		case e.Source == "townlog" && e.Type == "spawn":
			s.Spawns++
		case e.Source == "townlog" && e.Type == "done":
			s.Completions++
		case e.Source == "townlog" && e.Type == "crash":
			s.Crashes++
		case e.Source == "events" && e.Type == "merged":
			s.Merges++
		case e.Source == "events" && e.Type == "merge_failed":
			s.MergeFails++
		case e.Source == "mail":
			s.MailSent++
		case e.Source == "events":
			s.Events++
		}
	}
	return s
}

// discoverRigs returns rig names and paths for the given town root.
func discoverRigs(townRoot string) ([]*rig.Rig, error) {
	rigsConfigPath := filepath.Join(townRoot, "mayor", "rigs.json")
	rigsConfig, err := config.LoadRigsConfig(rigsConfigPath)
	if err != nil {
		rigsConfig = &config.RigsConfig{Rigs: make(map[string]config.RigEntry)}
	}
	g := git.NewGit(townRoot)
	rigMgr := rig.NewManager(townRoot, rigsConfig, g)
	return rigMgr.DiscoverRigs()
}

// rigMatchesFilter checks if a rig name matches the filter using exact segment matching (#5).
// Splits agent path on "/" and checks if any segment equals the filter exactly.
func rigMatchesFilter(agent, rigFilter string) bool {
	if rigFilter == "" {
		return true
	}
	for _, seg := range strings.Split(agent, "/") {
		if seg == rigFilter {
			return true
		}
	}
	return false
}

func collectGitCommits(opts CollectOptions, rigs []*rig.Rig) ([]JournalEntry, error) {
	var entries []JournalEntry

	for _, r := range rigs {
		if opts.Rig != "" && r.Name != opts.Rig {
			continue
		}

		rigDir := filepath.Join(r.Path, "mayor", "rig")
		if _, err := os.Stat(filepath.Join(rigDir, ".git")); err != nil {
			rigDir = r.Path
		}

		args := []string{"log", "--format=%H|%aI|%an|%s", "--all",
			"--since=" + opts.Since.Format(time.RFC3339),
			"--until=" + opts.Until.Format(time.RFC3339),
			"-n", "500"}

		cmd := exec.Command("git", args...)
		cmd.Dir = rigDir
		output, err := cmd.Output()
		if err != nil {
			continue // skip rigs that fail
		}

		scanner := bufio.NewScanner(strings.NewReader(string(output)))
		for scanner.Scan() {
			parts := strings.SplitN(scanner.Text(), "|", 4)
			if len(parts) < 4 {
				continue
			}
			ts, _ := time.Parse(time.RFC3339, parts[1])
			if ts.IsZero() {
				continue
			}
			entries = append(entries, JournalEntry{
				Timestamp: ts,
				Source:    "git",
				Type:      "commit",
				Actor:     parts[2],
				Summary:   parts[3],
				ID:        parts[0][:8],
				Rig:       r.Name,
			})
		}
	}

	return entries, nil
}

func collectBeadsActivity(opts CollectOptions, rigs []*rig.Rig) ([]JournalEntry, error) {
	var entries []JournalEntry

	for _, r := range rigs {
		if opts.Rig != "" && r.Name != opts.Rig {
			continue
		}

		// Use r.BeadsPath() for correct beads directory (#1)
		beadsDir := r.BeadsPath()
		b := beads.New(beadsDir)
		issues, err := b.List(beads.ListOptions{
			Status:   "all",
			Priority: -1,
		})
		if err != nil {
			continue
		}

		for _, issue := range issues {
			// Check created issues
			if issue.CreatedAt != "" {
				ts := parseTimestamp(issue.CreatedAt)
				if !ts.IsZero() && inWindow(ts, opts.Since, opts.Until) {
					entries = append(entries, JournalEntry{
						Timestamp: ts,
						Source:    "beads",
						Type:      "created",
						Actor:     issue.CreatedBy,
						Summary:   issue.Title,
						ID:        issue.ID,
						Rig:       r.Name,
					})
				}
			}

			// Check closed issues
			if issue.Status == "closed" && issue.ClosedAt != "" {
				ts := parseTimestamp(issue.ClosedAt)
				if ts.IsZero() {
					ts = parseTimestamp(issue.UpdatedAt)
				}
				if !ts.IsZero() && inWindow(ts, opts.Since, opts.Until) {
					entries = append(entries, JournalEntry{
						Timestamp: ts,
						Source:    "beads",
						Type:      "closed",
						Actor:     issue.Assignee,
						Summary:   issue.Title,
						ID:        issue.ID,
						Rig:       r.Name,
					})
				}
			}
		}
	}

	return entries, nil
}

func collectTownlogEvents(opts CollectOptions) ([]JournalEntry, error) {
	allEvents, err := townlog.ReadEvents(opts.TownRoot)
	if err != nil {
		return nil, err
	}

	filtered := townlog.FilterEvents(allEvents, townlog.Filter{
		Since: opts.Since,
	})

	var entries []JournalEntry
	for _, e := range filtered {
		if e.Timestamp.After(opts.Until) {
			continue
		}

		// Use exact segment matching for rig filter (#5)
		if opts.Rig != "" && !rigMatchesFilter(e.Agent, opts.Rig) {
			continue
		}

		// Build summary from Context or fall back to event type (#2)
		summary := e.Context
		if summary == "" {
			summary = string(e.Type)
		}

		entries = append(entries, JournalEntry{
			Timestamp: e.Timestamp,
			Source:    "townlog",
			Type:      string(e.Type),
			Actor:     e.Agent,
			Summary:   summary,
		})
	}

	return entries, nil
}

// collectEventsAndMail reads .events.jsonl once and produces both feed entries
// and mail entries, avoiding double-counting mail events (#6, #7).
func collectEventsAndMail(opts CollectOptions) (feedEntries []JournalEntry, mailEntries []JournalEntry, err error) {
	eventsPath := filepath.Join(opts.TownRoot, events.EventsFile)
	file, err := os.Open(eventsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var e events.Event
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			continue
		}

		ts, _ := time.Parse(time.RFC3339, e.Timestamp)
		if ts.IsZero() || !inWindow(ts, opts.Since, opts.Until) {
			continue
		}

		// Use exact segment matching for rig filter (#5)
		if opts.Rig != "" && !rigMatchesFilter(e.Actor, opts.Rig) {
			continue
		}

		if e.Type == events.TypeMail {
			// Mail events go to mail source only (#6)
			to, _ := e.Payload["to"].(string)
			subject, _ := e.Payload["subject"].(string)
			summary := fmt.Sprintf("%s → %s", e.Actor, to)
			if subject != "" {
				summary += ": " + subject
			}

			mailEntries = append(mailEntries, JournalEntry{
				Timestamp: ts,
				Source:    "mail",
				Type:      "sent",
				Actor:     e.Actor,
				Summary:   summary,
			})
		} else {
			// Non-mail events go to feed
			feedEntries = append(feedEntries, JournalEntry{
				Timestamp: ts,
				Source:    "events",
				Type:      e.Type,
				Actor:     e.Actor,
				Summary:   formatEventSummary(e),
			})
		}
	}

	return feedEntries, mailEntries, nil
}

func formatEventSummary(e events.Event) string {
	switch e.Type {
	case events.TypeSling:
		if bead, ok := e.Payload["bead"].(string); ok {
			return fmt.Sprintf("Slung %s", bead)
		}
		return "Slung work"
	case events.TypeMerged:
		if branch, ok := e.Payload["branch"].(string); ok {
			return fmt.Sprintf("Merged %s", branch)
		}
		return "Merged work"
	case events.TypeMergeFailed:
		if reason, ok := e.Payload["reason"].(string); ok {
			return fmt.Sprintf("Merge failed: %s", reason)
		}
		return "Merge failed"
	case events.TypeDone:
		if bead, ok := e.Payload["bead"].(string); ok {
			return fmt.Sprintf("Done %s", bead)
		}
		return "Done"
	case events.TypeSpawn:
		if p, ok := e.Payload["polecat"].(string); ok {
			return fmt.Sprintf("Spawned %s", p)
		}
		return "Spawned"
	default:
		return e.Type
	}
}

func parseTimestamp(s string) time.Time {
	formats := []string{
		time.RFC3339,
		"2006-01-02 15:04",
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func inWindow(ts, since, until time.Time) bool {
	return !ts.Before(since) && !ts.After(until)
}
