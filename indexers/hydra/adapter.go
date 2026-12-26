// Package hydra indexes the THC Hydra network login tool into the spellbook.
//
// Fixtures hold sanitized output from hydra -h captured on Ubuntu 24.04 with
// Hydra 9.5. Hydra has no subcommands, so the adapter emits a single root
// entry with the documented single-dash options, positional arguments, and
// supported service summary. Index parses the committed fixtures offline and
// deterministically; it never executes hydra and never accesses the network.
package hydra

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

// Tool constants for the Hydra adapter.
const (
	toolID         = "hydra"
	toolName       = "hydra"
	toolSummary    = "Tool to guess/crack valid login/password pairs"
	sourceKind     = "help"
	sourceRef      = "hydra -h (THC Hydra v9.5) on Ubuntu 24.04 (package 9.5-1build3)"
	adapterVersion = "1"

	rootIntent = "login password crack brute force brute-force credential credentials attack network service ssh ftp http https imap pop3 smtp smb rdp vnc mysql postgres redis telnet"
)

// Adapter implements spellbook.Adapter for Hydra.
type Adapter struct{}

// New returns the Hydra spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the Hydra spellbook result.
// It never executes hydra and never accesses the network.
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
		return spellbook.Result{}, errors.New("hydra: help.json is missing the root hydra help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	text := helpadapter.SanitizeHelp(rootRaw)
	parsed := parseHelp(text)
	if len(parsed.flags) == 0 {
		return spellbook.Result{}, errors.New("hydra: no options parsed from help text")
	}
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	summary = strings.Join(strings.Fields(summary), " ")
	if summary == "" {
		summary = toolSummary
	}
	explanation := summary
	if parsed.services != "" {
		explanation = helpadapter.TruncateText(summary+" Supported services: "+parsed.services, 1000)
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
		SourceRef:   "fixture:hydra",
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("hydra root: %w", err)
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
