// Package john indexes John the Ripper into the spellbook.
//
// Fixtures hold sanitized output from the Debian/Ubuntu john 1.9.0 no-argument
// usage output and the man john page captured on Ubuntu 24.04. john has no
// subcommands, so the adapter emits a single root entry with the documented
// options and positional password-file argument. Index parses the committed
// fixtures offline and deterministically; it never executes john and never
// accesses the network.
package john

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

// Tool constants for the john adapter.
const (
	toolID         = "john"
	toolName       = "john"
	toolSummary    = "Password cracker for weak passwords"
	sourceKind     = "manpage"
	sourceRef      = "john 1.9.0 no-argument usage and man john on Ubuntu 24.04 (package 1.9.0-2build1)"
	adapterVersion = "1"

	rootIntent = "john ripper password cracker crack hash audit weak wordlist dictionary single incremental rules restore show test format users groups shells salts"
)

// Adapter implements spellbook.Adapter for john.
type Adapter struct{}

// New returns the john spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the john spellbook result.
// It never executes john and never accesses the network.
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
		return spellbook.Result{}, errors.New("john: help.json is missing the root john help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	text := helpadapter.SanitizeHelp(rootRaw)
	parsed := parseHelp(text)
	if len(parsed.flags) == 0 {
		return spellbook.Result{}, errors.New("john: no options parsed from help text")
	}
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	summary = strings.Join(strings.Fields(summary), " ")
	if summary == "" {
		summary = toolSummary
	}
	explanation := "John the Ripper is a password cracker that finds weak passwords in password files. " +
		"It supports single crack, wordlist, and incremental modes and understands DES, BSDI, MD5, bcrypt, AFS, LM, and crypt ciphertext formats. " +
		"Options may be given with one or two leading dashes."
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
		SourceRef:   "fixture:john",
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("john root: %w", err)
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
