// Package sqlmap indexes the sqlmap SQL injection tool into the spellbook.
//
// Fixtures hold sanitized output from sqlmap -hh captured on Ubuntu 24.04
// with sqlmap 1.8.4. sqlmap has no subcommands, so the adapter emits a single
// root entry with the documented target, request, detection, enumeration,
// file system, operating system, and general options. Index parses the
// committed fixtures offline and deterministically; it never executes sqlmap
// and never accesses the network.
package sqlmap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// Tool constants for the sqlmap adapter.
const (
	toolID         = "sqlmap"
	toolName       = "sqlmap"
	toolSummary    = "Automatic SQL injection and database takeover tool"
	sourceKind     = "help"
	sourceRef      = "sqlmap 1.8.4 -hh on Ubuntu 24.04 (package 1.8.4-1)"
	adapterVersion = "1"

	rootIntent = "sql injection sqli database exploit pentest vulnerability scan enumerate enumeration dump target url request cookie proxy tor tamper level risk technique"
)

// Adapter implements spellbook.Adapter for sqlmap.
type Adapter struct{}

// New returns the sqlmap spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the sqlmap spellbook result.
// It never executes sqlmap and never accesses the network.
func (a *Adapter) Index(ctx context.Context, fixtureDir string) (spellbook.Result, error) {
	if err := ctx.Err(); err != nil {
		return spellbook.Result{}, err
	}
	meta, texts, err := helpadapter.LoadFixtures(fixtureDir, toolID, toolName, sourceKind, sourceRef, adapterVersion)
	if err != nil {
		return spellbook.Result{}, err
	}
	rootRaw, ok := texts[""]
	if !ok || strings.TrimSpace(rootRaw) == "" {
		return spellbook.Result{}, errors.New("sqlmap: help.json is missing the root sqlmap help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	text := helpadapter.SanitizeHelp(rootRaw)
	parsed := parseHelp(text)
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	summary = oneLine(summary)
	if summary == "" {
		summary = toolSummary
	}
	explanation := buildExplanation(summary, parsed.headings)
	if explanation == "" {
		explanation = summary
	}
	entry := spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: explanation,
		Synopsis:    parsed.synopsis,
		Usage:       parsed.usage,
		Args:        parsed.args,
		Flags:       parsed.flags,
		Examples:    examples[""],
		SourceRef:   "fixture:sqlmap",
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("sqlmap root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// buildExplanation constructs a short plain-language paragraph from the tool
// summary and the option category headings present in the captured help.
func buildExplanation(summary string, headings []string) string {
	if len(headings) == 0 {
		return summary
	}
	lowered := make([]string, 0, len(headings))
	for _, heading := range headings {
		heading = strings.TrimSpace(heading)
		if heading == "" {
			continue
		}
		lowered = append(lowered, strings.ToLower(heading[:1])+heading[1:])
	}
	if len(lowered) == 0 {
		return summary
	}
	return helpadapter.TruncateText(summary+" Options cover "+strings.Join(lowered, ", ")+".", 1000)
}

// oneLine trims and collapses whitespace to a single line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// loadExamples reads optional fixtures/examples.json. Missing files are
// allowed so the adapter still indexes help-only fixture sets.
func loadExamples(fixtureDir string) (map[string][]spellbook.Example, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "examples.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read examples.json: %w", err)
	}
	var parsed examplesFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse examples.json: %w", err)
	}
	return parsed.Examples, nil
}
