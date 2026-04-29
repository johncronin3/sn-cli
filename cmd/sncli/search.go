package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gookit/color"
	"github.com/jonhadfield/gosn-v2/cache"
	"github.com/jonhadfield/gosn-v2/common"
	"github.com/jonhadfield/gosn-v2/items"
	sncli "github.com/jonhadfield/sn-cli/internal/sncli"
	"github.com/pterm/pterm"
	"github.com/sahilm/fuzzy"
	"github.com/urfave/cli/v2"
	"gopkg.in/yaml.v3"   // ← Add this line
)

func cmdSearch() *cli.Command {
	return &cli.Command{
		Name:    "search",
		Usage:   "search notes by title and content",
		Aliases: []string{"find"},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "query",
				Aliases: []string{"q"},
				Usage:   "search query (optional if --tag is used)",
			},
			&cli.BoolFlag{
				Name:    "content",
				Aliases: []string{"c"},
				Usage:   "search in note content (slower but more thorough)",
				Value:   true,
			},
			&cli.BoolFlag{
				Name:    "fuzzy",
				Aliases: []string{"f"},
				Usage:   "enable fuzzy matching",
			},
			&cli.BoolFlag{
				Name:  "case-sensitive",
				Usage: "case-sensitive search",
			},
			&cli.StringFlag{
				Name:  "tag",
				Usage: "filter by tag (case-insensitive). Example: --tag DailyJournal",
			},
			// === TIME FILTERS ===
			&cli.StringFlag{
				Name:  "created-after",
				Usage: "only notes created after this ISO8601 time (e.g. 2026-04-01T00:00:00Z)",
			},
			&cli.StringFlag{
				Name:  "created-before",
				Usage: "only notes created before this ISO8601 time",
			},
			&cli.StringFlag{
				Name:  "updated-after",
				Usage: "only notes updated after this ISO8601 time",
			},
			&cli.StringFlag{
				Name:  "updated-before",
				Usage: "only notes updated before this ISO8601 time",
			},
			&cli.IntFlag{
				Name:    "limit",
				Aliases: []string{"l"},
				Usage:   "maximum number of results",
				Value:   0,
			},
			&cli.StringFlag{
				Name:  "output",
				Value: "table",
				Usage: "output format (table, rich, json, yaml)",
			},
			&cli.BoolFlag{
				Name:  "full-text",
				Usage: "include full note text in JSON/YAML output (default: metadata only)",
			},
			&cli.BoolFlag{
				Name:  "offline",
				Usage: "search offline without syncing",
			},
		},
		Action: func(c *cli.Context) error {
			return processSearch(c, getOpts(c))
		},
	}
}

// Helper: Flexible datetime parser (supports many common formats)
func parseFlexibleTime(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,                    // 2026-04-27T10:41:25.082Z
		"2006-01-02T15:04:05Z07:00",    // with timezone
		"2006-01-02T15:04:05",           // without timezone
		"2006-01-02 15:04:05",           // space separated
		"2006-01-02",                    // date only
	}

	for _, layout := range layouts {
		t, err := time.Parse(layout, s)
		if err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("could not parse time: %s", s)
}

func processSearch(c *cli.Context, opts configOptsOutput) error {
	query := c.String("query")
	tag := strings.TrimSpace(c.String("tag"))

	if query == "" && tag == "" {
		return fmt.Errorf("search query is required (or use --tag alone to list notes with that tag)")
	}

	// Get session
	session, _, err := cache.GetSession(common.NewHTTPClient(), opts.useSession, opts.sessKey, opts.server, opts.debug)
	if err != nil {
		return err
	}
	session.CacheDBPath, err = cache.GenCacheDBPath(session, opts.cacheDBDir, snAppName)
	if err != nil {
		return err
	}

	var rawNotes items.Items

	if tag != "" {
		// === RELIABLE TAG FILTER (reference-based, same as tag cloud/stats) ===
		rawTags, allNotes, err := getItemsViaSync(&session, opts.debug)
		if err != nil {
			return fmt.Errorf("failed to load tags for filtering: %w", err)
		}

		rawNotes, err = getNotesForTag(rawTags, allNotes, tag)
		if err != nil {
			return err
		}

		if len(rawNotes) == 0 {
			pterm.Warning.Printf("No notes found with tag '%s'\n", tag)
			return nil
		}
		pterm.Info.Printf("🔖 Filtered to tag '%s' (%d notes found)\n", tag, len(rawNotes))
	} else {
		// === Original fast path (no tag) ===
		noteFilter := items.Filter{Type: common.SNItemTypeNote}
		filters := []items.Filter{noteFilter}

		// === TIME FILTERS ===
		if v := c.String("created-after"); v != "" {
			filters = append(filters, items.Filter{Type: common.SNItemTypeNote, Key: "CreatedAt", Comparison: ">", Value: v})
		}
		if v := c.String("created-before"); v != "" {
			filters = append(filters, items.Filter{Type: common.SNItemTypeNote, Key: "CreatedAt", Comparison: "<", Value: v})
		}
		if v := c.String("updated-after"); v != "" {
			filters = append(filters, items.Filter{Type: common.SNItemTypeNote, Key: "UpdatedAt", Comparison: ">", Value: v})
		}
		if v := c.String("updated-before"); v != "" {
			filters = append(filters, items.Filter{Type: common.SNItemTypeNote, Key: "UpdatedAt", Comparison: "<", Value: v})
		}

		// Exclude trash
		filters = append(filters, items.Filter{
			Type:       common.SNItemTypeNote,
			Key:        "Trash",
			Comparison: "!=",
			Value:      "true",
		})

		getNoteConfig := sncli.GetNoteConfig{
			Session: &session,
			Filters: items.ItemFilters{
				MatchAny: false,
				Filters:  filters,
			},
			Debug: opts.debug,
		}
		rawNotes, err = getNoteConfig.Run()
		if err != nil {
			return err
		}
	}

	// Perform search
	results := searchNotes(rawNotes, query, c.Bool("content"), c.Bool("fuzzy"), c.Bool("case-sensitive"))

	// Apply limit
	if limit := c.Int("limit"); limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	if len(results) == 0 {
		if tag != "" && query != "" {
			pterm.Info.Printf("No matches found for '%s' in tag '%s'\n", query, tag)
		} else {
			pterm.Info.Println("No matches found")
		}
		return nil
	}

	output := c.String("output")
	fullText := c.Bool("full-text")
	switch output {
	case "json", "yaml":
		var itemsList items.Items
		for _, r := range results {
			note := r.Note
			if !fullText {
				note.Content.Text = "" // metadata only by default
			}
			itemsList = append(itemsList, note)
		}
		return outputNotesFormat(c, itemsList, output)
	default: // table or rich
		return displaySearchResults(results, query)
	}
}

// SearchResult represents a search match
type SearchResult struct {
	Note         *items.Note
	Score        int
	MatchInTitle bool
	MatchInBody  bool
	Preview      string
}

// searchNotes performs the actual search
func searchNotes(notes items.Items, query string, searchContent bool, fuzzyMatch bool, caseSensitive bool) []SearchResult {
	var results []SearchResult

	// Prepare query for comparison
	searchQuery := query
	if !caseSensitive {
		searchQuery = strings.ToLower(query)
	}

	for _, item := range notes {
		note := item.(*items.Note)

		title := note.Content.GetTitle()
		text := note.Content.GetText()

		if !caseSensitive {
			title = strings.ToLower(title)
			text = strings.ToLower(text)
		}

		var matchInTitle, matchInBody bool
		var score int

		if fuzzyMatch {
			// Fuzzy matching using fuzzy.Find
			titleResults := fuzzy.Find(searchQuery, []string{title})
			matchInTitle = len(titleResults) > 0
			if matchInTitle {
				score += 200 // Weight title matches higher
			}

			if searchContent {
				bodyResults := fuzzy.Find(searchQuery, []string{text})
				matchInBody = len(bodyResults) > 0
				if matchInBody {
					score += 100
				}
			}
		} else {
			// Exact substring matching
			matchInTitle = strings.Contains(title, searchQuery)
			if matchInTitle {
				score += 100 // Higher score for title matches
			}

			if searchContent {
				matchInBody = strings.Contains(text, searchQuery)
				if matchInBody {
					score += 50
				}
			}
		}

		if matchInTitle || matchInBody {
			preview := generateSearchPreview(text, query, caseSensitive)
			results = append(results, SearchResult{
				Note:         note,
				Score:        score,
				MatchInTitle: matchInTitle,
				MatchInBody:  matchInBody,
				Preview:      preview,
			})
		}
	}

	// Sort by score descending
	for i := 0; i < len(results); i++ {
		for j := i + 1; j < len(results); j++ {
			if results[j].Score > results[i].Score {
				results[i], results[j] = results[j], results[i]
			}
		}
	}

	return results
}

// generateSearchPreview creates a preview showing context around the match
func generateSearchPreview(text, query string, caseSensitive bool) string {
	searchText := text
	searchQuery := query
	if !caseSensitive {
		searchText = strings.ToLower(text)
		searchQuery = strings.ToLower(query)
	}

	index := strings.Index(searchText, searchQuery)
	if index == -1 {
		// No match in body, show beginning
		if len(text) > 100 {
			return text[:100] + "..."
		}
		return text
	}

	// Show context around match
	start := index - 50
	if start < 0 {
		start = 0
	}

	end := index + len(query) + 50
	if end > len(text) {
		end = len(text)
	}

	preview := text[start:end]

	// Add ellipsis
	if start > 0 {
		preview = "..." + preview
	}
	if end < len(text) {
		preview = preview + "..."
	}

	// Clean up newlines for preview
	preview = strings.ReplaceAll(preview, "\n", " ")

	return preview
}

// displaySearchResults shows search results in a table
func displaySearchResults(results []SearchResult, query string) error {
	pterm.DefaultSection.Printf("Search Results for \"%s\"", query)
	pterm.Println()

	tableData := [][]string{
		{color.Cyan.Sprint("#"), color.Cyan.Sprint("Title"), color.Cyan.Sprint("Match"), color.Cyan.Sprint("Preview")},
	}

	for i, result := range results {
		var matchType string
		if result.MatchInTitle && result.MatchInBody {
			matchType = color.Green.Sprint("Title + Body")
		} else if result.MatchInTitle {
			matchType = color.Yellow.Sprint("Title")
		} else {
			matchType = color.Cyan.Sprint("Body")
		}

		title := truncateTitle(result.Note.Content.GetTitle(), 35)
		preview := truncateString(result.Preview, 50)

		tableData = append(tableData, []string{
			color.Gray.Sprint(fmt.Sprintf("%d", i+1)),
			title,
			matchType,
			color.Gray.Sprint(preview),
		})
	}

	pterm.DefaultTable.WithHasHeader(true).
		WithHeaderStyle(pterm.NewStyle(pterm.FgLightCyan, pterm.Bold)).
		WithData(tableData).
		WithBoxed(true).
		Render()

	pterm.Info.Printf("Total: %d result(s)\n", len(results))

	return nil
}

// outputNotesFormat outputs notes in JSON or YAML format (full content + references)
func outputNotesFormat(c *cli.Context, notes items.Items, format string) error {
	if len(notes) == 0 {
		fmt.Println("[]")
		return nil
	}

	output := strings.ToLower(format)

	if output == "json" {
		type NoteJSON struct {
			UUID        string      `json:"uuid"`
			ContentType string      `json:"content_type"`
			Content     interface{} `json:"content"` // includes references array
			CreatedAt   string      `json:"created_at"`
			UpdatedAt   string      `json:"updated_at"`
		}

		var notesJSON []NoteJSON
		for _, n := range notes {
			note := n.(*items.Note)
			notesJSON = append(notesJSON, NoteJSON{
				UUID:        note.UUID,
				ContentType: note.ContentType,
				Content:     note.Content, // ← full content including references
				CreatedAt:   note.CreatedAt,
				UpdatedAt:   note.UpdatedAt,
			})
		}

		b, err := json.MarshalIndent(notesJSON, "", "  ")
		if err != nil {
			return err
		}
		fmt.Printf("{\n  \"items\": %s\n}\n", string(b))
		return nil
	}

	if output == "yaml" {
		b, err := yaml.Marshal(notes)
		if err != nil {
			return err
		}
		fmt.Printf("---\n%s", string(b))
		return nil
	}

	return fmt.Errorf("unsupported output format: %s", format)
}


// getNotesForTag returns only the notes that belong to the specified tag (case-insensitive match).
// If tagName is empty, it returns all notes unchanged.
// This reuses the exact same Tag → Note reference logic you already have in ShowTagCloud/ShowTagStats.
func getNotesForTag(rawTags, rawNotes items.Items, tagName string) (items.Items, error) {
	if tagName == "" {
		return rawNotes, nil // no filter applied
	}

	// Find the tag (case-insensitive)
	var targetTag *items.Tag
	for _, item := range rawTags {
		if tag, ok := item.(*items.Tag); ok {
			if strings.EqualFold(tag.Content.GetTitle(), tagName) {
				targetTag = tag
				break
			}
		}
	}

	if targetTag == nil {
		return nil, fmt.Errorf("tag '%s' not found", tagName)
	}

	// Collect all Note UUIDs referenced by this tag
	noteUUIDs := make(map[string]bool)
	for _, ref := range targetTag.Content.References() {
		if ref.ContentType == common.SNItemTypeNote {
			noteUUIDs[ref.UUID] = true
		}
	}

	// Filter the notes
	var filtered items.Items
	for _, item := range rawNotes {
		if note, ok := item.(*items.Note); ok {
			if noteUUIDs[note.UUID] {
				filtered = append(filtered, note)
			}
		}
	}

	return filtered, nil
}