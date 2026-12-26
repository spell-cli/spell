// Package tshark indexes the TShark network protocol analyzer into the
// spellbook.
//
// TShark has no subcommands, so the adapter produces a single root entry with
// its full documented option list. Index reads the committed `tshark -h` and
// tshark(1) man page fixtures and is deterministic and offline. Capturing help
// output is confined to fixture generation; Index never executes tshark or
// touches the network.
package tshark

import (
	"context"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// Tool constants for the tshark adapter.
const (
	toolID         = "tshark"
	toolName       = "tshark"
	toolSummary    = "Dump and analyze network traffic"
	sourceKind     = "manpage"
	sourceRef      = "TShark (Wireshark) 4.2.2 -h and tshark(1) man page on Ubuntu 24.04"
	adapterVersion = "1"
	maxExplanation = 2000

	// rootIntent lists search keywords for the root command, including
	// packet capture, pcap files, filters, output fields, and common
	// protocols inspected with TShark.
	rootIntent = "capture packets pcap pcapng wireshark filter display fields protocol analyze network traffic interface http dns tls tcp udp"
)

// Adapter implements spellbook.Adapter for tshark.
type Adapter struct{}

// New returns the tshark spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// Index parses the committed fixtures and returns the tshark spellbook result.
// It never executes tshark and never accesses the network.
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

	helpText := helpadapter.SanitizeHelp(rootRaw)
	manText = helpadapter.SanitizeHelp(manText)
	help := parseHelp(helpText)
	manFlags := parseManFlags(manText)
	flags := mergeFlags(help.flags, manFlags)

	summary := meta.Summary
	if summary == "" {
		summary = toolSummary
	}
	explanation := parseManDescription(manText)
	if explanation == "" {
		explanation = summary
	}
	if len(help.usage) == 0 {
		help.synopsis = "tshark [options] ..."
		help.usage = []string{help.synopsis}
	}

	entry := spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: truncateText(explanation, maxExplanation),
		Synopsis:    help.synopsis,
		Usage:       help.usage,
		Flags:       flags,
		Examples:    examples[""],
		RiskHints:   nil,
		SourceRef:   "fixture:tshark",
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, err
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}
