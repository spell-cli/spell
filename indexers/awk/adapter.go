// Package awk indexes the GNU awk (gawk) command line tool into the
// spellbook.
//
// awk has no subcommands, so the adapter produces a single root entry with
// its documented POSIX and GNU long options. Index reads committed fixtures
// under the package fixtures directory and is deterministic and offline.
package awk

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

// metaFile is shared fixture metadata.
type metaFile = helpadapter.FixtureMeta

// Tool constants for the awk adapter.
const (
	toolID     = "awk"
	toolName   = "awk"
	sourceKind = "help"
	sourceRef  = "err0r Ubuntu 24.04: GNU Awk 5.2.1 --help"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the one line tool description stored in meta.json.
	toolSummary = "Pattern scanning and processing language"

	// rootIntent lists the search keywords for the root command.
	rootIntent = "awk fields columns text processing pattern scanning language report record line separator script filter"

	// maxExplanation caps the generated explanation length in runes.
	maxExplanation = 2000
)

// Adapter implements spellbook.Adapter for awk.
type Adapter struct{}

// New returns the awk spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func ID() string { return toolID }

// ID returns the stable tool identifier for the adapter.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the awk result. Entries
// are derived only from files under fixtureDir; no binary is executed.
func (a *Adapter) Index(ctx context.Context, fixtureDir string) (spellbook.Result, error) {
	if err := ctx.Err(); err != nil {
		return spellbook.Result{}, err
	}
	meta, texts, err := helpadapter.LoadFixtures(fixtureDir, toolID, toolName, sourceKind, sourceRef, adapterVersion)
	if err != nil {
		return spellbook.Result{}, err
	}
	if strings.TrimSpace(meta.Version) == "" {
		return spellbook.Result{}, errors.New("awk: meta.json has empty version")
	}
	raw, ok := texts[""]
	if !ok || strings.TrimSpace(raw) == "" {
		return spellbook.Result{}, errors.New("awk: help.json is missing the root awk help text")
	}
	text := helpadapter.SanitizeHelp(raw)
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}
	entry := buildEntry(meta, parseHelp(text))
	if rootExamples := examples[""]; len(rootExamples) > 0 {
		entry.Examples = rootExamples
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("awk root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// loadExamples reads optional fixtures/examples.json. A missing file is
// allowed so help-only fixture sets continue to index.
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
