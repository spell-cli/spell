// Package nmap indexes the Nmap network scanner into the spellbook.
//
// Nmap exposes scan techniques, host discovery, scripting, timing, evasion,
// and output controls as options of one binary rather than as subcommands.
// The adapter therefore produces a single root entry whose flags are parsed
// from the committed nmap --help and nmap(1) man page fixtures. Index reads
// only files under the package fixtures directory and is deterministic and
// offline. Refresh recaptures those fixtures from a local nmap binary and the
// local man page; all binary execution is confined to Refresh.
package nmap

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

// Tool constants for the nmap adapter.
const (
	toolID     = "nmap"
	toolName   = "nmap"
	envBinary  = "SPELL_NMAP_BIN"
	sourceKind = "manpage"
	sourceRef  = "nmap 7.94SVN --help and nmap(1) man page on Ubuntu 24.04"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the one line tool description stored in meta.json.
	toolSummary = "Network exploration tool and security / port scanner"

	// rootIntent lists the search keywords for the root command.
	rootIntent = "scan ports host network service version script vuln firewall nmap discovery os detection probe target"

	// maxExplanation caps the generated explanation length in runes.
	maxExplanation = 2000
)

// Adapter implements spellbook.Adapter and spellbook.Refresher for nmap.
type Adapter struct{}

// New returns the nmap spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func ID() string { return toolID }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the nmap tool result. It
// emits one root entry and never executes nmap or accesses the network.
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
		return spellbook.Result{}, errors.New("nmap: help.json is missing the root help text")
	}
	manBytes, err := os.ReadFile(filepath.Join(fixtureDir, "man.txt"))
	if err != nil {
		return spellbook.Result{}, fmt.Errorf("nmap: read man.txt: %w", err)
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
		return spellbook.Result{}, fmt.Errorf("nmap root: %w", err)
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
