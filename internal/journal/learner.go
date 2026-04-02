package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ExtractedMemory represents a single memory extracted by the LLM.
type ExtractedMemory struct {
	Type    string `json:"type"`    // feedback, project, user, reference
	Key     string `json:"key"`     // slug identifier
	Content string `json:"content"` // memory body (< 500 chars)
	Action  string `json:"action"`  // "create" or "update"
}

// ExtractionResult is the structured output from the LLM.
type ExtractionResult struct {
	Memories []ExtractedMemory `json:"memories"`
}

// LearnOptions configures the knowledge extraction.
type LearnOptions struct {
	Days            int
	ExistingMemories map[string]string // key -> value from kv store
}

// ReadJournals reads journal markdown files for the last N days from ~/.gastown/journals/.
func ReadJournals(days int) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home dir: %w", err)
	}

	baseDir := filepath.Join(home, ".gastown", "journals")
	now := time.Now()
	var contents []string

	for i := 0; i < days; i++ {
		date := now.AddDate(0, 0, -i)
		path := filepath.Join(baseDir,
			date.Format("2006"), date.Format("01"),
			date.Format("2006-01-02")+".md")

		data, err := os.ReadFile(path)
		if err != nil {
			continue // missing days are normal
		}
		contents = append(contents, string(data))
	}

	if len(contents) == 0 {
		return "", fmt.Errorf("no journal files found for the last %d days in %s", days, baseDir)
	}

	return strings.Join(contents, "\n---\n\n"), nil
}

// BuildExtractionPrompt constructs the prompt for Claude to extract durable knowledge.
func BuildExtractionPrompt(journalContent string, existingMemories map[string]string) string {
	var b strings.Builder

	b.WriteString(`You are a knowledge extractor for Gas Town, an autonomous multi-agent system.

Your job: read the journal entries below and extract durable knowledge that should persist across sessions. Output a JSON object with a "memories" array.

## Memory Types

- **feedback**: Process improvements, behavioral corrections, what worked/didn't work
- **project**: Technical decisions, architectural choices, ongoing initiatives
- **user**: Preferences, expertise, role information about the human operator
- **reference**: External links, dashboards, documentation pointers

## Rules

1. Each memory must have: type, key (slug), content (< 500 chars), action ("create" or "update")
2. DO NOT duplicate existing memories — use action "update" if refining an existing one
3. Include **Why:** and **How to apply:** in the content
4. Focus on insights that will be useful in FUTURE sessions
5. Skip ephemeral details (specific commit hashes, session IDs, timestamps)
6. Skip things derivable from code or git history
7. If nothing worth extracting, return {"memories": []}

`)

	// Include existing memories so LLM can avoid duplicates
	if len(existingMemories) > 0 {
		b.WriteString("## Existing Memories\n\n")
		// Sort keys for deterministic output
		keys := make([]string, 0, len(existingMemories))
		for k := range existingMemories {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			fmt.Fprintf(&b, "- **%s**: %s\n", k, existingMemories[k])
		}
		b.WriteString("\n")
	}

	b.WriteString("## Journal Entries\n\n")
	b.WriteString(journalContent)
	b.WriteString("\n\n## Output\n\nRespond with ONLY a JSON object matching this schema:\n")
	b.WriteString(`{"memories": [{"type": "feedback|project|user|reference", "key": "slug-key", "content": "Memory text with Why: and How to apply:", "action": "create|update"}]}`)
	b.WriteString("\n")

	return b.String()
}

// ParseExtractionResult parses the LLM JSON output into an ExtractionResult.
func ParseExtractionResult(output string) (*ExtractionResult, error) {
	// The LLM may wrap JSON in markdown code fences — strip them
	output = strings.TrimSpace(output)
	if strings.HasPrefix(output, "```") {
		lines := strings.Split(output, "\n")
		// Remove first and last lines (code fence markers)
		if len(lines) >= 3 {
			lines = lines[1 : len(lines)-1]
		}
		output = strings.Join(lines, "\n")
	}
	output = strings.TrimSpace(output)

	var result ExtractionResult
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return nil, fmt.Errorf("parsing LLM output: %w\nRaw output:\n%s", err, output)
	}

	// Validate
	validTypes := map[string]bool{
		"feedback": true, "project": true,
		"user": true, "reference": true,
	}
	for i, m := range result.Memories {
		if !validTypes[m.Type] {
			return nil, fmt.Errorf("memory %d has invalid type %q", i, m.Type)
		}
		if m.Key == "" {
			return nil, fmt.Errorf("memory %d has empty key", i)
		}
		if m.Content == "" {
			return nil, fmt.Errorf("memory %d has empty content", i)
		}
		if m.Action != "create" && m.Action != "update" {
			return nil, fmt.Errorf("memory %d has invalid action %q", i, m.Action)
		}
	}

	return &result, nil
}
