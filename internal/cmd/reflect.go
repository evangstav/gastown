package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
)

var reflectDate string

var reflectCmd = &cobra.Command{
	Use:     "reflect",
	GroupID: GroupWork,
	Short:   "Open a journal entry in your editor for annotation",
	Long: `Open a daily journal in $EDITOR for human review and annotation.

The human can add corrections, insights, or context that gt learn can
later extract into durable knowledge.

Examples:
  gt reflect              # Open today's journal
  gt reflect --date=2026-04-01  # Specific date`,
	RunE: runReflect,
}

func init() {
	reflectCmd.Flags().StringVar(&reflectDate, "date", "", "Journal date (YYYY-MM-DD). Default: today")
	rootCmd.AddCommand(reflectCmd)
}

func runReflect(cmd *cobra.Command, args []string) error {
	// Determine date
	var date time.Time
	if reflectDate != "" {
		var err error
		date, err = time.Parse("2006-01-02", reflectDate)
		if err != nil {
			return fmt.Errorf("invalid --date (expected YYYY-MM-DD): %w", err)
		}
	} else {
		date = time.Now()
	}

	// Build journal file path
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("getting home dir: %w", err)
	}

	path := filepath.Join(home, ".gastown", "journals",
		date.Format("2006"), date.Format("01"),
		date.Format("2006-01-02")+".md")

	// Check file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("no journal found for %s\nRun 'gt journal' to generate one first", date.Format("2006-01-02"))
	}

	// Open in editor
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}

	editorCmd := exec.Command(editor, path)
	editorCmd.Stdin = os.Stdin
	editorCmd.Stdout = os.Stdout
	editorCmd.Stderr = os.Stderr

	return editorCmd.Run()
}
