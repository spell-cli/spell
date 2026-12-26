// Package gpg indexes the GnuPG command line tool into the spellbook.
//
// gpg is a single command whose documented options select operations such as
// signing, encryption, key listing, and key management. The adapter produces
// one option-style root entry. Index reads the committed fixtures and is
// deterministic and offline; it never executes gpg or accesses the network.
// Captured fixtures include `gpg --help`, `gpg --dump-options`, and the
// relevant gpg(1) man page text. Only options with captured help or man page
// descriptions are indexed, while dump-options.txt is kept as provenance for
// the complete accepted option name list and validated by the package tests.
package gpg

import (
	"context"
	"errors"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// Tool constants for the gpg adapter.
const (
	toolID         = "gpg"
	toolName       = "gpg"
	toolSummary    = "OpenPGP encryption and signing tool"
	sourceKind     = "manpage"
	sourceRef      = "GnuPG 2.4.4 --help, --dump-options, and gpg(1) man page on Ubuntu 24.04"
	adapterVersion = "1"
	maxExplanation = 2000

	// rootIntent lists search keywords for the root command, covering the
	// common OpenPGP operations and key management vocabulary.
	rootIntent = "encrypt decrypt sign verify key keys import export armor symmetric pgp openpgp signature recipient keyring passphrase"
)

// errMissingRootHelp reports a help.json without the root command entry.
var errMissingRootHelp = errors.New("gpg: help.json is missing the root help text")

// Adapter implements spellbook.Adapter for gpg.
type Adapter struct{}

// New returns the gpg spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// Index parses the committed fixtures and returns the gpg spellbook result.
// It never executes gpg and never accesses any keyring or network.
func (a *Adapter) Index(ctx context.Context, fixtureDir string) (spellbook.Result, error) {
	if err := ctx.Err(); err != nil {
		return spellbook.Result{}, err
	}
	meta, texts, err := helpadapter.LoadFixtures(fixtureDir, toolID, toolName, sourceKind, sourceRef, adapterVersion)
	if err != nil {
		return spellbook.Result{}, err
	}
	rootRaw, ok := texts[""]
	if !ok {
		return spellbook.Result{}, errMissingRootHelp
	}
	manText, err := loadOptionalFixture(fixtureDir, "man.txt")
	if err != nil {
		return spellbook.Result{}, err
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	help := parseHelp(helpadapter.SanitizeHelp(rootRaw))
	manText = helpadapter.SanitizeHelp(manText)
	manFlags := parseManFlags(manText)
	flags := mergeFlags(manFlags, help.flags)

	summary := meta.Summary
	if summary == "" {
		summary = toolSummary
	}
	explanation := parseManDescription(manText)
	if explanation == "" {
		explanation = summary
	}
	usage := help.usage
	synopsis := help.synopsis
	if len(usage) == 0 {
		synopsis = "gpg [options] [files]"
		usage = []string{synopsis}
	}

	entry := spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: truncateText(explanation, maxExplanation),
		Synopsis:    synopsis,
		Usage:       usage,
		Args:        []spellbook.Arg{{Name: "files", Required: false, Variadic: true, Description: "Files to process"}},
		Flags:       flags,
		Examples:    examples[""],
		RiskHints:   nil,
		SourceRef:   "fixture:gpg",
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, err
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}
