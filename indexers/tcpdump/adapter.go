// Package tcpdump indexes the tcpdump packet capture tool into the spellbook.
//
// Tcpdump exposes capture, savefile, output formatting, and privilege options
// as flags of one binary, followed by a pcap-filter expression. The adapter
// produces a single root entry whose flags are parsed from the committed
// tcpdump --help and tcpdump(8) man page fixtures. Index reads only files
// under the package fixtures directory and is deterministic and offline.
// Refresh recaptures those fixtures from a local tcpdump binary and the local
// man page; all binary execution is confined to Refresh.
package tcpdump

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

// Tool constants for the tcpdump adapter.
const (
	toolID     = "tcpdump"
	toolName   = "tcpdump"
	envBinary  = "SPELL_TCPDUMP_BIN"
	sourceKind = "manpage"
	sourceRef  = "tcpdump 4.99.4 --help and tcpdump(8) man page on Ubuntu 24.04"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the one line tool description stored in meta.json.
	toolSummary = "Dump traffic on a network"

	// rootIntent lists the search keywords for the root command.
	rootIntent = "capture packets interface filter pcap network tcpdump dump traffic sniffer expression"

	// maxExplanation caps the generated explanation length in runes.
	maxExplanation = 2000
)

// Adapter implements spellbook.Adapter and spellbook.Refresher for tcpdump.
type Adapter struct{}

// New returns the tcpdump spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func ID() string { return toolID }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the tcpdump tool result. It
// emits one root entry and never executes tcpdump or accesses the network.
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
		return spellbook.Result{}, errors.New("tcpdump: help.json is missing the root help text")
	}
	manBytes, err := os.ReadFile(filepath.Join(fixtureDir, "man.txt"))
	if err != nil {
		return spellbook.Result{}, fmt.Errorf("tcpdump: read man.txt: %w", err)
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}
	parsed, err := parse(helpadapter.SanitizeHelp(rootText), helpadapter.SanitizeHelp(string(manBytes)))
	if err != nil {
		return spellbook.Result{}, err
	}
	summary := meta.Summary
	if summary == "" {
		summary = toolSummary
	}
	entry := buildEntry(parsed, summary, examples[""])
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("tcpdump root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// buildEntry converts parsed help and man page data into the root entry.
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
		Args:        d.args,
		Flags:       d.flags,
		Examples:    examples,
		SourceRef:   "fixture:man.txt",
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
