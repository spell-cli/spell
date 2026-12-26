// Package socat indexes the socat relay utility into the spellbook.
//
// socat has no subcommands, so the adapter produces one root entry. Command
// line options and usage examples come from socat -h; the synopsis and
// explanatory prose come from the socat(1) man page. Most address types are
// positional argument syntax rather than flags. Index reads committed
// fixtures only and is deterministic and offline.
package socat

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

// Tool constants for the socat adapter.
const (
	toolID     = "socat"
	toolName   = "socat"
	sourceKind = "manpage"
	sourceRef  = "socat 1.8.0.0 socat(1), socat -h, and socat -hh on Ubuntu 24.04"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the fallback one line tool description.
	toolSummary = "Multipurpose relay (SOcket CAT)"

	// rootIntent lists search keywords for the root command.
	rootIntent = "connect relay tunnel proxy tcp udp unix socket ssl forward listen address pipe file"
)

// Adapter implements spellbook.Adapter for socat.
type Adapter struct{}

// New returns the socat spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// docsFile mirrors the captured documentation fixture.
type docsFile struct {
	Man string `json:"man"`
}

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the socat result. It
// neither executes socat nor opens network connections.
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
		return spellbook.Result{}, errors.New("socat: help.json is missing the root help text")
	}
	man, err := loadMan(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}
	entry := buildEntry(meta, helpadapter.SanitizeHelp(rootRaw), man, examples[""])
	if entry.Synopsis == "" {
		return spellbook.Result{}, errors.New("socat: no usage line found in fixtures")
	}
	if len(entry.Flags) == 0 {
		return spellbook.Result{}, errors.New("socat: no options found in help fixture")
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("socat root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// loadMan reads the sanitized man page fixture.
func loadMan(fixtureDir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "docs.json"))
	if err != nil {
		return "", fmt.Errorf("read socat docs.json: %w", err)
	}
	var docs docsFile
	if err := json.Unmarshal(data, &docs); err != nil {
		return "", fmt.Errorf("parse socat docs.json: %w", err)
	}
	if strings.TrimSpace(docs.Man) == "" {
		return "", errors.New("socat: docs.json has an empty man page")
	}
	return helpadapter.SanitizeHelp(docs.Man), nil
}

// loadExamples reads optional fixtures/examples.json. A missing file is
// allowed so the adapter still indexes help and man fixtures by themselves.
func loadExamples(fixtureDir string) (map[string][]spellbook.Example, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "examples.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read socat examples.json: %w", err)
	}
	var parsed examplesFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse socat examples.json: %w", err)
	}
	return parsed.Examples, nil
}
