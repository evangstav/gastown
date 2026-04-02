package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/steveyegge/gastown/internal/journal"
	"github.com/steveyegge/gastown/internal/workspace"
)

var (
	journalSince string
	journalRig   string
	journalJSON  bool
)

var journalCmd = &cobra.Command{
	Use:     "journal",
	GroupID: GroupDiag,
	Short:   "Generate daily activity journal from all data sources",
	Long: `Collect daily activity from all Gas Town data sources and format as
structured markdown.

Data sources:
  - Git: commits across all rigs
  - Beads: issues created and closed
  - Townlog: agent lifecycle events (spawn, done, crash, kill)
  - Events feed: sling, hook, handoff, merge events
  - Mail: messages sent between agents

Output is written to ~/.gastown/journals/YYYY/MM/YYYY-MM-DD.md and also
printed to stdout.

Examples:
  gt journal              # Today's journal
  gt journal --since=48h  # Last 48 hours
  gt journal --rig=gastown # Single rig only
  gt journal --json       # Raw JSON output`,
	RunE: runJournal,
}

func init() {
	journalCmd.Flags().StringVar(&journalSince, "since", "", "Collection window (e.g., 24h, 48h, 7d). Default: today")
	journalCmd.Flags().StringVar(&journalRig, "rig", "", "Filter to a single rig")
	journalCmd.Flags().BoolVar(&journalJSON, "json", false, "Output raw JSON instead of markdown")

	rootCmd.AddCommand(journalCmd)
}

func runJournal(cmd *cobra.Command, args []string) error {
	townRoot, err := workspace.FindFromCwdOrError()
	if err != nil {
		return fmt.Errorf("not in a Gas Town workspace: %w", err)
	}

	// Determine time window
	now := time.Now()
	var since time.Time

	if journalSince != "" {
		duration, err := parseSinceDuration(journalSince)
		if err != nil {
			return fmt.Errorf("invalid --since: %w", err)
		}
		since = now.Add(-duration)
	} else {
		// Default: start of today
		y, m, d := now.Date()
		since = time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	}

	// Collect
	j, err := journal.Collect(journal.CollectOptions{
		TownRoot: townRoot,
		Since:    since,
		Until:    now,
		Rig:      journalRig,
	})
	if err != nil {
		return fmt.Errorf("collection failed: %w", err)
	}

	// Output
	if journalJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(j)
	}

	md := journal.FormatMarkdown(j)
	fmt.Print(md)

	// Write to file
	if err := writeJournalFile(j, md); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not write journal file: %v\n", err)
	}

	return nil
}

func writeJournalFile(j *journal.DailyJournal, md string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	date, err := time.Parse("2006-01-02", j.Date)
	if err != nil {
		return err
	}

	dir := filepath.Join(home, ".gastown", "journals",
		date.Format("2006"), date.Format("01"))

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	path := filepath.Join(dir, j.Date+".md")
	if err := os.WriteFile(path, []byte(md), 0o644); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "Journal written to %s\n", path)
	return nil
}

func parseSinceDuration(s string) (time.Duration, error) {
	if strings.HasSuffix(s, "d") {
		days := strings.TrimSuffix(s, "d")
		var d int
		if _, err := fmt.Sscanf(days, "%d", &d); err != nil {
			return 0, fmt.Errorf("invalid days format: %s", s)
		}
		return time.Duration(d) * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}
