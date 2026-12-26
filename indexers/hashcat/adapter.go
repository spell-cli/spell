// Package hashcat indexes the hashcat password recovery tool into the
// spellbook.
//
// Fixtures hold sanitized output from hashcat --help captured on Ubuntu 24.04
// with hashcat 6.2.6. hashcat has no subcommands, so the adapter emits a
// single root entry with the documented options, attack modes, hash modes,
// positional arguments, and basic examples. Index parses the committed
// fixtures offline and deterministically; it never executes hashcat and never
// accesses the network.
package hashcat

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

// Tool constants for the hashcat adapter.
const (
	toolID         = "hashcat"
	toolName       = "hashcat"
	toolSummary    = "Advanced password recovery and hash cracking tool"
	sourceKind     = "help"
	sourceRef      = "hashcat --help (v6.2.6) on Ubuntu 24.04 (package 6.2.6+ds1-1build2)"
	adapterVersion = "1"

	rootIntent = "password hash crack cracker recovery brute force brute-force wordlist dictionary mask rule rules attack gpu cpu mode benchmark"
)

// representativeHashModes lists widely used hash modes summarized in the
// explanation. Their names come from the captured hash mode table.
var representativeHashModes = []string{"0", "100", "1000", "1400", "1800", "3200", "22000"}

// Adapter implements spellbook.Adapter for hashcat.
type Adapter struct{}

// New returns the hashcat spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the hashcat spellbook
// result. It never executes hashcat and never accesses the network.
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
		return spellbook.Result{}, errors.New("hashcat: help.json is missing the root hashcat help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	text := helpadapter.SanitizeHelp(rootRaw)
	parsed := parseHelp(text)
	if len(parsed.flags) == 0 {
		return spellbook.Result{}, errors.New("hashcat: no options parsed from help text")
	}
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	summary = strings.Join(strings.Fields(summary), " ")
	if summary == "" {
		summary = toolSummary
	}
	entry := spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      buildIntent(parsed),
		Explanation: buildExplanation(summary, parsed),
		Synopsis:    parsed.synopsis,
		Usage:       parsed.usage,
		Args:        parsed.args,
		Flags:       parsed.flags,
		Examples:    examples[""],
		SourceRef:   "fixture:hashcat",
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("hashcat root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}

// buildExplanation summarizes the attack modes and representative hash modes
// parsed from the captured help.
func buildExplanation(summary string, parsed parsedHelp) string {
	var b strings.Builder
	b.WriteString(summary)
	if len(parsed.attackModes) > 0 {
		names := make([]string, 0, len(parsed.attackModes))
		for _, mode := range parsed.attackModes {
			names = append(names, mode.ID+" "+mode.Name)
		}
		b.WriteString(". Attack modes: ")
		b.WriteString(strings.Join(names, ", "))
	}
	byID := make(map[string]string, len(parsed.hashModes))
	for _, mode := range parsed.hashModes {
		byID[mode.ID] = mode.Name
	}
	selected := make([]string, 0, len(representativeHashModes))
	for _, id := range representativeHashModes {
		if name, ok := byID[id]; ok {
			selected = append(selected, id+" "+name)
		}
	}
	if len(selected) > 0 {
		b.WriteString(". Documented hash modes include ")
		b.WriteString(strings.Join(selected, ", "))
	}
	if len(parsed.hashModes) > 0 {
		fmt.Fprintf(&b, " (%d hash modes documented).", len(parsed.hashModes))
	} else {
		b.WriteString(".")
	}
	return helpadapter.TruncateText(b.String(), 1200)
}

// buildIntent adds every attack mode and hash mode name to the base search
// keywords. The spellbook schema has no dedicated modes field, so Intent
// keeps all documented modes searchable without bloating the explanation.
func buildIntent(parsed parsedHelp) string {
	seen := make(map[string]bool)
	var words []string
	add := func(text string) {
		for _, word := range strings.Fields(strings.ToLower(text)) {
			word = strings.Trim(word, ",;.()[]{}:/|")
			if word == "" || seen[word] {
				continue
			}
			seen[word] = true
			words = append(words, word)
		}
	}
	add(rootIntent)
	for _, mode := range parsed.attackModes {
		add(mode.ID)
		add(mode.Name)
	}
	for _, mode := range parsed.hashModes {
		add(mode.ID)
		add(mode.Name)
	}
	return strings.Join(words, " ")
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
