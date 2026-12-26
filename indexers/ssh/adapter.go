// Package ssh indexes the OpenSSH client into the spellbook.
//
// ssh has no subcommands, so the adapter produces one root entry. Usage and
// version provenance come from the short ssh usage output; flags, arguments,
// and explanatory prose come from the man ssh(1) page. Index reads committed
// fixtures only and is deterministic and offline.
package ssh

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

// Tool constants for the ssh adapter.
const (
	toolID     = "ssh"
	toolName   = "ssh"
	sourceKind = "manpage"
	sourceRef  = "OpenSSH_9.6p1 Ubuntu-3ubuntu13.20 ssh(1) and ssh usage on Ubuntu 24.04"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the fallback one line tool description.
	toolSummary = "OpenSSH remote login client"

	// rootIntent lists search keywords for the root command.
	rootIntent = "remote shell login execute command tunnel port forward sftp proxy jump key auth"
)

// Adapter implements spellbook.Adapter for ssh.
type Adapter struct{}

// New returns the ssh spellbook adapter.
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

// Index parses the committed fixtures and returns the ssh result. It neither
// executes ssh nor opens network connections.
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
		return spellbook.Result{}, errors.New("ssh: help.json is missing the root usage text")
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
		return spellbook.Result{}, errors.New("ssh: no usage line found in help fixture")
	}
	if len(entry.Flags) == 0 {
		return spellbook.Result{}, errors.New("ssh: no options found in man fixture")
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("ssh root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// loadMan reads the sanitized man page fixture.
func loadMan(fixtureDir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "docs.json"))
	if err != nil {
		return "", fmt.Errorf("read ssh docs.json: %w", err)
	}
	var docs docsFile
	if err := json.Unmarshal(data, &docs); err != nil {
		return "", fmt.Errorf("parse ssh docs.json: %w", err)
	}
	if strings.TrimSpace(docs.Man) == "" {
		return "", errors.New("ssh: docs.json has an empty man page")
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
		return nil, fmt.Errorf("read ssh examples.json: %w", err)
	}
	var parsed examplesFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse ssh examples.json: %w", err)
	}
	return parsed.Examples, nil
}
