// Package cmake indexes the CMake command line tool into the spellbook.
//
// CMake exposes project configuration, build, install, script, and help modes
// as options of one binary rather than as subcommands. The adapter therefore
// produces a single root entry whose flags, usage lines, and description are
// parsed from the committed cmake --help fixture. Index reads only files under
// the package fixtures directory and is deterministic and offline. Refresh
// recaptures those fixtures from a local cmake binary; all binary execution is
// confined to Refresh.
package cmake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// metaFile is shared fixture metadata.
type metaFile = helpadapter.FixtureMeta

// Tool constants for the cmake adapter.
const (
	toolID     = "cmake"
	toolName   = "cmake"
	envBinary  = "SPELL_CMAKE_BIN"
	sourceKind = "help"
	sourceRef  = "cmake 3.28.3 --version and --help on Ubuntu 24.04"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the one line tool description stored in meta.json.
	toolSummary = "Cross-platform build system generator"

	// rootIntent lists the search keywords for the root command.
	rootIntent = "configure build install project generator toolchain compile source directory cache preset"

	// maxExplanation caps the generated explanation length in runes.
	maxExplanation = 2000
)

// Adapter implements spellbook.Adapter and spellbook.Refresher for cmake.
type Adapter struct{}

// New returns the cmake spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func ID() string { return toolID }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the cmake tool result. It
// emits one root entry and never executes cmake or accesses the network.
func (a *Adapter) Index(ctx context.Context, fixtureDir string) (spellbook.Result, error) {
	if err := ctx.Err(); err != nil {
		return spellbook.Result{}, err
	}
	meta, texts, err := helpadapter.LoadFixtures(fixtureDir, toolID, toolName, sourceKind, sourceRef, adapterVersion)
	if err != nil {
		return spellbook.Result{}, err
	}
	rootText, ok := texts[""]
	if !ok || rootText == "" {
		return spellbook.Result{}, errors.New("cmake: help.json is missing the root help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}
	parsed := parseHelp(helpadapter.SanitizeHelp(rootText))
	summary := meta.Summary
	if summary == "" {
		summary = toolSummary
	}
	entry := buildEntry(parsed, summary, examples[""])
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("cmake root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// buildEntry converts parsed help data into the single root entry.
func buildEntry(d doc, summary string, examples []spellbook.Example) spellbook.Entry {
	explanation := d.description
	if explanation == "" {
		explanation = summary
	}
	explanation = truncateText(explanation, maxExplanation)
	return spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: explanation,
		Synopsis:    d.synopsis,
		Usage:       d.usage,
		Args:        usageArgs(d.usage, d.flags),
		Flags:       d.flags,
		Examples:    examples,
		SourceRef:   "fixture:help.json",
	}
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
