// Package nikto indexes the Nikto web server scanner into the spellbook.
//
// Fixtures hold sanitized output from nikto -Help captured on Ubuntu 24.04
// with Nikto 2.1.5. Nikto has no subcommands, so the adapter emits a single
// root entry with the documented single-dash options. Index parses the
// committed fixtures offline and deterministically; it never executes nikto
// and never accesses the network.
package nikto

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

// Tool constants for the Nikto adapter.
const (
	toolID         = "nikto"
	toolName       = "nikto"
	toolSummary    = "Web server scanner"
	sourceKind     = "help"
	sourceRef      = "nikto -Help (Nikto 2.1.5) on Ubuntu 24.04 (package 1:2.1.5-3.1)"
	adapterVersion = "1"

	rootIntent = "web server scanner vulnerability scan cgi http https ssl host port plugins tuning evasion authentication nikto"
)

// Adapter implements spellbook.Adapter for Nikto.
type Adapter struct{}

// New returns the Nikto spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the Nikto spellbook result.
// It never executes nikto and never accesses the network.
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
		return spellbook.Result{}, errors.New("nikto: help.json is missing the root nikto help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	text := helpadapter.SanitizeHelp(rootRaw)
	parsed := parseHelp(text)
	if len(parsed.flags) == 0 {
		return spellbook.Result{}, errors.New("nikto: no options parsed from help text")
	}
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	summary = strings.Join(strings.Fields(summary), " ")
	if summary == "" {
		summary = toolSummary
	}
	explanation := summary + " Scans web servers with configurable plugins, tuning, evasion, authentication, SSL, and output options."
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
		SourceRef:   "fixture:nikto",
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("nikto root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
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
