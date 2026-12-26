// Package svn implements the spellbook adapter for the Subversion command line
// client. Fixtures hold sanitized output from "svn help" and
// "svn help <subcommand>". Index parses those committed fixtures offline and
// deterministically, producing a root entry plus one entry per subcommand.
package svn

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

// Stable identifiers and defaults for generated svn spellbook data.
const (
	toolID         = "svn"
	toolName       = "svn"
	toolSummary    = "Subversion command-line client"
	sourceKind     = "help"
	sourceRef      = "svn 1.14.3 help output on Ubuntu 24.04 (subversion 1.14.3-1build4)"
	adapterVersion = "1"
	maxExplanation = 2000
	entrySourceRef = "fixture:svn"
	rootIntent     = "version control scm repository commit checkout update status diff log merge branch tag revert"
)

// Adapter implements spellbook.Adapter for svn.
type Adapter struct{}

// New returns the svn spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file. The examples
// are canonical commands captured from the svn help and manual pages.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the svn spellbook result.
// It reads only fixtureDir, never executes svn, and never accesses the network.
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
		return spellbook.Result{}, errors.New("svn: help.json is missing the root svn help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	rootParsed := parseRootHelp(helpadapter.SanitizeHelp(rootRaw))
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	rootExplanation := rootParsed.Explanation
	if rootExplanation == "" {
		rootExplanation = summary
	}
	root := spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: rootExplanation,
		Synopsis:    rootParsed.Synopsis,
		Usage:       rootParsed.Usage,
		SourceRef:   entrySourceRef,
	}
	root.Normalize()
	if err := root.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("svn root: %w", err)
	}

	keys := helpadapter.SortedKeys(texts)
	entries := make([]spellbook.Entry, 0, len(keys))
	entries = append(entries, root)
	seen := map[string]bool{root.ID: true}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return spellbook.Result{}, err
		}
		path := helpadapter.SplitPathKey(key)
		if len(path) == 0 {
			continue
		}
		cmd := path[len(path)-1]
		parsed := parseSubcommandHelp(cmd, helpadapter.SanitizeHelp(texts[key]))
		entry := buildEntry(key, path, parsed, examples[key])
		if seen[entry.ID] {
			return spellbook.Result{}, fmt.Errorf("svn: duplicate entry id %q", entry.ID)
		}
		seen[entry.ID] = true
		entries = append(entries, entry)
	}

	return spellbook.Result{Tool: meta.ToolInfo(), Entries: entries}, nil
}

// buildEntry assembles, normalizes, and validates one subcommand entry.
func buildEntry(key string, path []string, parsed parsedHelp, examples []spellbook.Example) spellbook.Entry {
	summary := parsed.Summary
	if summary == "" {
		summary = helpadapter.HumanizePath(path, toolName)
	}
	explanation := parsed.Explanation
	if explanation == "" {
		explanation = summary
	}
	entry := spellbook.Entry{
		ID:          spellbook.NewID(toolID, path...),
		Tool:        toolID,
		Path:        path,
		Summary:     summary,
		Intent:      intentFor(key, path, parsed.Aliases),
		Explanation: explanation,
		Synopsis:    parsed.Synopsis,
		Usage:       parsed.Usage,
		Args:        svnArgs(parsed.Usage, path[0]),
		Flags:       parsed.Flags,
		Examples:    cleanExamples(examples),
		RiskHints:   riskHints(key),
		SourceRef:   entrySourceRef,
	}
	entry.Normalize()
	return entry
}

// cleanExamples trims example fields and drops entries without a command.
func cleanExamples(examples []spellbook.Example) []spellbook.Example {
	if len(examples) == 0 {
		return nil
	}
	out := make([]spellbook.Example, 0, len(examples))
	for _, ex := range examples {
		ex.Command = strings.TrimSpace(ex.Command)
		ex.Description = strings.Join(strings.Fields(ex.Description), " ")
		if ex.Command != "" {
			out = append(out, ex)
		}
	}
	return out
}

// loadExamples reads optional fixtures/examples.json. Missing files are
// allowed so help-only fixture sets remain valid.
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

// riskHints reports commands that delete or discard versioned data.
func riskHints(cmd string) []string {
	switch cmd {
	case "delete", "revert", "cleanup", "propdel":
		return []string{"destructive"}
	}
	return nil
}

// intentSynonyms maps svn subcommands to deterministic search keywords.
var intentSynonyms = map[string]string{
	"add":        "schedule create new track version",
	"auth":       "credentials authentication password cache login",
	"blame":      "praise annotate ann author history line last changed",
	"cat":        "view print show output contents file",
	"changelist": "cl group subset associate dissociate",
	"checkout":   "co clone working copy fetch",
	"cleanup":    "recover interrupted lock remove unversioned ignored pristines",
	"commit":     "ci checkin save send changes message",
	"copy":       "cp duplicate clone branch tag",
	"delete":     "del remove rm erase remove files directories",
	"diff":       "di compare changes patch differences",
	"export":     "clean copy unversioned tree archive",
	"help":       "usage documentation commands",
	"import":     "add unversioned tree repository",
	"info":       "show details information target",
	"list":       "ls directory entries browse",
	"lock":       "exclusive reserve",
	"log":        "history revisions messages commits",
	"merge":      "integrate branch changes tracking",
	"mergeinfo":  "merge tracking history information",
	"mkdir":      "create directory folder",
	"move":       "mv rename ren relocate",
	"patch":      "apply diff unidiff",
	"propdel":    "pdel pd delete remove property",
	"propedit":   "pedit pe edit property",
	"propget":    "pget pg get print show property",
	"proplist":   "plist pl list properties props",
	"propset":    "pset ps set property props",
	"relocate":   "repository root url move working copy",
	"resolve":    "conflict conflicts resolution",
	"resolved":   "conflict remove state mark resolved",
	"revert":     "undo restore discard local changes",
	"status":     "stat st state working copy changes",
	"switch":     "sw branch url relocate working copy",
	"unlock":     "release lock",
	"update":     "up pull fetch latest revision",
	"upgrade":    "metadata format working copy",
}

// aliasesByCommand records the aliases printed in each subcommand header.
var aliasesByCommand = map[string][]string{
	"blame":      {"praise", "annotate", "ann"},
	"changelist": {"cl"},
	"checkout":   {"co"},
	"commit":     {"ci"},
	"copy":       {"cp"},
	"delete":     {"del", "remove", "rm"},
	"diff":       {"di"},
	"help":       {"?", "h"},
	"list":       {"ls"},
	"move":       {"mv", "rename", "ren"},
	"propdel":    {"pdel", "pd"},
	"propedit":   {"pedit", "pe"},
	"propget":    {"pget", "pg"},
	"proplist":   {"plist", "pl"},
	"propset":    {"pset", "ps"},
	"status":     {"stat", "st"},
	"switch":     {"sw"},
	"update":     {"up"},
}

// intentFor builds the intent keyword string for a subcommand from its name,
// documented aliases, and curated synonyms.
func intentFor(key string, path []string, aliases []string) string {
	words := make([]string, 0, 8)
	seen := make(map[string]bool)
	add := func(w string) {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" || seen[w] {
			return
		}
		seen[w] = true
		words = append(words, w)
	}
	cmd := key
	if len(path) > 0 {
		cmd = path[len(path)-1]
	}
	add(cmd)
	for _, alias := range aliases {
		add(alias)
	}
	if len(aliases) == 0 {
		for _, alias := range aliasesByCommand[cmd] {
			add(alias)
		}
	}
	for _, w := range strings.Fields(intentSynonyms[cmd]) {
		add(w)
	}
	if key != cmd {
		for _, w := range strings.Fields(key) {
			add(w)
		}
	}
	return strings.Join(words, " ")
}
