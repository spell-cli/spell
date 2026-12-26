// Package grep indexes the GNU grep command line tool into the spellbook.
//
// grep has no subcommands, so the adapter produces a single root entry with
// the full documented option list. Index reads committed fixtures under the
// package fixtures directory and is deterministic and offline.
package grep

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

// Tool constants for the grep adapter.
const (
	toolID     = "grep"
	toolName   = "grep"
	sourceKind = "help"
	sourceRef  = "err0r Ubuntu 24.04: grep (GNU grep) 3.11 --help"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the one line tool description stored in meta.json.
	toolSummary = "Search for PATTERNS in each FILE"

	// rootIntent lists the search keywords for the root command.
	rootIntent = "grep search pattern regex regexp lines text files recursive match filter print invert case string"

	// maxExplanation caps the generated explanation length in runes.
	maxExplanation = 2000
)

// Adapter implements spellbook.Adapter for grep.
type Adapter struct{}

// New returns the grep spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func ID() string { return toolID }

// ID returns the stable tool identifier for the adapter.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the grep result. Entries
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
		return spellbook.Result{}, errors.New("grep: meta.json has empty version")
	}
	raw, ok := texts[""]
	if !ok || strings.TrimSpace(raw) == "" {
		return spellbook.Result{}, errors.New("grep: help.json is missing the root grep help text")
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
		return spellbook.Result{}, fmt.Errorf("grep root: %w", err)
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
