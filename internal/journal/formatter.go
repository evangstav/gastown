package journal

import (
	"fmt"
	"strings"
	"time"
)

// FormatMarkdown renders a DailyJournal as structured markdown.
func FormatMarkdown(j *DailyJournal) string {
	var b strings.Builder

	// Header
	date, _ := time.Parse("2006-01-02", j.Date)
	dayName := date.Format("Monday")
	fmt.Fprintf(&b, "# Gas Town Journal — %s (%s)\n\n", j.Date, dayName)

	window := fmt.Sprintf("%s to %s",
		j.Since.Format("2006-01-02 15:04"),
		j.Until.Format("2006-01-02 15:04"))
	fmt.Fprintf(&b, "> Collection window: %s\n\n", window)

	// Summary stats
	b.WriteString("## Summary\n\n")
	b.WriteString("| Metric | Count |\n")
	b.WriteString("|--------|-------|\n")
	fmt.Fprintf(&b, "| Commits | %d |\n", j.Stats.Commits)
	fmt.Fprintf(&b, "| Beads created | %d |\n", j.Stats.BeadsCreated)
	fmt.Fprintf(&b, "| Beads closed | %d |\n", j.Stats.BeadsClosed)
	fmt.Fprintf(&b, "| Agent spawns | %d |\n", j.Stats.Spawns)
	fmt.Fprintf(&b, "| Completions | %d |\n", j.Stats.Completions)
	fmt.Fprintf(&b, "| Crashes | %d |\n", j.Stats.Crashes)
	fmt.Fprintf(&b, "| Merges | %d |\n", j.Stats.Merges)
	fmt.Fprintf(&b, "| Merge failures | %d |\n", j.Stats.MergeFails)
	fmt.Fprintf(&b, "| Mail sent | %d |\n", j.Stats.MailSent)
	b.WriteString("\n")

	if len(j.Entries) == 0 {
		b.WriteString("*No activity recorded.*\n")
		return b.String()
	}

	// Group entries by source
	bySource := groupBySource(j.Entries)

	// Git commits
	if commits, ok := bySource["git"]; ok && len(commits) > 0 {
		b.WriteString("## Git Commits\n\n")
		for _, e := range commits {
			rigTag := ""
			if e.Rig != "" {
				rigTag = fmt.Sprintf("[%s] ", e.Rig)
			}
			fmt.Fprintf(&b, "- `%s` %s%s (%s, %s)\n",
				e.ID, rigTag, e.Summary, e.Actor, e.Timestamp.Format("15:04"))
		}
		b.WriteString("\n")
	}

	// Beads activity
	created := filterType(bySource["beads"], "created")
	closed := filterType(bySource["beads"], "closed")
	if len(created) > 0 || len(closed) > 0 {
		b.WriteString("## Beads Activity\n\n")
		if len(created) > 0 {
			b.WriteString("### Created\n\n")
			for _, e := range created {
				fmt.Fprintf(&b, "- **%s** — %s (by %s, %s)\n",
					e.ID, e.Summary, e.Actor, e.Timestamp.Format("15:04"))
			}
			b.WriteString("\n")
		}
		if len(closed) > 0 {
			b.WriteString("### Closed\n\n")
			for _, e := range closed {
				fmt.Fprintf(&b, "- **%s** — %s (by %s, %s)\n",
					e.ID, e.Summary, e.Actor, e.Timestamp.Format("15:04"))
			}
			b.WriteString("\n")
		}
	}

	// Agent lifecycle (townlog)
	if townlogs, ok := bySource["townlog"]; ok && len(townlogs) > 0 {
		b.WriteString("## Agent Lifecycle\n\n")
		for _, e := range townlogs {
			icon := lifecycleIcon(e.Type)
			summary := e.Summary
			if summary == "" {
				summary = e.Type
			}
			fmt.Fprintf(&b, "- %s %s — %s (%s)\n",
				icon, e.Actor, summary, e.Timestamp.Format("15:04"))
		}
		b.WriteString("\n")
	}

	// Events feed (sling, hook, merge, etc.)
	if feedEvents, ok := bySource["events"]; ok && len(feedEvents) > 0 {
		b.WriteString("## Events\n\n")
		for _, e := range feedEvents {
			fmt.Fprintf(&b, "- [%s] %s — %s (%s)\n",
				e.Type, e.Actor, e.Summary, e.Timestamp.Format("15:04"))
		}
		b.WriteString("\n")
	}

	// Mail
	if mails, ok := bySource["mail"]; ok && len(mails) > 0 {
		b.WriteString("## Mail\n\n")
		for _, e := range mails {
			fmt.Fprintf(&b, "- %s (%s)\n",
				e.Summary, e.Timestamp.Format("15:04"))
		}
		b.WriteString("\n")
	}

	// Timeline (chronological view of everything)
	b.WriteString("## Timeline\n\n")
	b.WriteString("| Time | Source | Actor | Event |\n")
	b.WriteString("|------|--------|-------|-------|\n")
	for _, e := range j.Entries {
		summary := e.Summary
		if len(summary) > 60 {
			summary = summary[:57] + "..."
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n",
			e.Timestamp.Format("15:04:05"), e.Source, e.Actor, summary)
	}
	b.WriteString("\n")

	return b.String()
}

func groupBySource(entries []JournalEntry) map[string][]JournalEntry {
	m := make(map[string][]JournalEntry)
	for _, e := range entries {
		m[e.Source] = append(m[e.Source], e)
	}
	return m
}

func filterType(entries []JournalEntry, typ string) []JournalEntry {
	var out []JournalEntry
	for _, e := range entries {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

// lifecycleIcon returns a Unicode icon for agent lifecycle event types (#12).
func lifecycleIcon(eventType string) string {
	switch eventType {
	case "spawn":
		return "\u25B6" // ▶
	case "done":
		return "\u2714" // ✔
	case "crash":
		return "\u2718" // ✘
	case "kill":
		return "\u2620" // ☠
	case "handoff":
		return "\u21C0" // ⇀
	case "wake":
		return "\u23F0" // ⏰
	default:
		return "\u2022" // •
	}
}
