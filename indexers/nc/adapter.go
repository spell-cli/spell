// Package nc indexes the OpenBSD netcat client into the spellbook.
//
// nc has no subcommands, so the adapter produces one root entry. Version and
// usage come from nc -h; flags, arguments, and prose come from the nc(1) man
// page. Index reads committed fixtures only and is deterministic and offline.
package nc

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

// Tool constants for the nc adapter.
const (
	toolID     = "nc"
	toolName   = "nc"
	sourceKind = "manpage"
	sourceRef  = "OpenBSD netcat 1.226 (Debian patchlevel 1.226-1ubuntu2) nc(1) and nc -h on Ubuntu 24.04"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the fallback one line tool description.
	toolSummary = "Arbitrary TCP and UDP connections and listens"

	// rootIntent lists search keywords for the root command.
	rootIntent = "netcat tcp udp unix socket connect listen scan port proxy relay client server"
)

// Adapter implements spellbook.Adapter for nc.
type Adapter struct{}

// New returns the nc spellbook adapter.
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

// Index parses the committed fixtures and returns the nc result. It neither
// executes nc nor opens network connections.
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
		return spellbook.Result{}, errors.New("nc: help.json is missing the root help text")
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
		return spellbook.Result{}, errors.New("nc: no usage line found in help fixture")
	}
	if len(entry.Flags) == 0 {
		return spellbook.Result{}, errors.New("nc: no options found in man fixture")
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("nc root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// loadMan reads the sanitized man page fixture.
func loadMan(fixtureDir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "docs.json"))
	if err != nil {
		return "", fmt.Errorf("read nc docs.json: %w", err)
	}
	var docs docsFile
	if err := json.Unmarshal(data, &docs); err != nil {
		return "", fmt.Errorf("parse nc docs.json: %w", err)
	}
	if strings.TrimSpace(docs.Man) == "" {
		return "", errors.New("nc: docs.json has an empty man page")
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
		return nil, fmt.Errorf("read nc examples.json: %w", err)
	}
	var parsed examplesFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse nc examples.json: %w", err)
	}
	return parsed.Examples, nil
}
