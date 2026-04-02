package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/steveyegge/gastown/internal/journal"
	"github.com/steveyegge/gastown/internal/style"
)

var (
	learnDays   int
	learnDryRun bool
)

var learnCmd = &cobra.Command{
	Use:     "learn",
	GroupID: GroupWork,
	Short:   "Extract durable knowledge from recent journal entries",
	Long: `Read recent journal entries and use Claude to extract durable knowledge
into the beads memory store.

Spawns a short-lived Claude session that reads journal content and
existing memories, then creates or updates memories with insights
worth preserving across sessions.

Examples:
  gt learn              # Last 3 days of journals
  gt learn --days=7     # Last week
  gt learn --dry-run    # Preview the extraction prompt`,
	RunE: runLearn,
}

func init() {
	learnCmd.Flags().IntVar(&learnDays, "days", 3, "Number of days of journals to process")
	learnCmd.Flags().BoolVar(&learnDryRun, "dry-run", false, "Preview extraction prompt without running Claude")

	rootCmd.AddCommand(learnCmd)
}

func runLearn(cmd *cobra.Command, args []string) error {
	// 1. Read journal files
	journalContent, err := journal.ReadJournals(learnDays)
	if err != nil {
		return fmt.Errorf("reading journals: %w", err)
	}

	// 2. Read existing memories
	kvs, err := bdKvListJSON()
	if err != nil {
		// Non-fatal — proceed without existing memories
		fmt.Fprintf(os.Stderr, "Warning: could not read existing memories: %v\n", err)
		kvs = map[string]string{}
	}

	// Filter to memory.* keys only
	existing := make(map[string]string)
	for k, v := range kvs {
		if strings.HasPrefix(k, memoryKeyPrefix) {
			existing[k] = v
		}
	}

	// 3. Build extraction prompt
	prompt := journal.BuildExtractionPrompt(journalContent, existing)

	// 4. Dry run: print prompt and exit
	if learnDryRun {
		fmt.Println(prompt)
		return nil
	}

	// 5. Run Claude in print mode
	fmt.Fprintf(os.Stderr, "Extracting knowledge from %d days of journals...\n", learnDays)

	claudeCmd := exec.Command("claude", "-p", "--model", "haiku", "--output-format", "text")
	claudeCmd.Stdin = strings.NewReader(prompt)
	claudeCmd.Stderr = os.Stderr
	out, err := claudeCmd.Output()
	if err != nil {
		return fmt.Errorf("claude extraction failed: %w", err)
	}

	// 6. Parse structured output
	result, err := journal.ParseExtractionResult(string(out))
	if err != nil {
		return fmt.Errorf("parsing extraction result: %w", err)
	}

	if len(result.Memories) == 0 {
		fmt.Println("No new knowledge to extract.")
		return nil
	}

	// 7. Store memories via bd kv set
	var created, updated int
	for _, m := range result.Memories {
		fullKey := memoryKeyPrefix + m.Type + "." + sanitizeKey(m.Key)
		if err := bdKvSet(fullKey, m.Content); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to store %s: %v\n", m.Key, err)
			continue
		}
		if m.Action == "update" {
			updated++
		} else {
			created++
		}
		displayKey := m.Type + "/" + m.Key
		fmt.Printf("  %s %s: %s\n", style.Success.Render("✓"), m.Action, style.Bold.Render(displayKey))
	}

	fmt.Printf("\n%s Extracted %d memories (%d new, %d updated)\n",
		style.Success.Render("✓"), created+updated, created, updated)

	return nil
}
