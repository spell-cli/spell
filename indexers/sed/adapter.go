// Package sed indexes the GNU sed command line tool into the spellbook.
//
// sed has no subcommands, so the adapter produces a single root entry with
// its documented options. Index reads committed fixtures under the package
// fixtures directory and is deterministic and offline.
package sed

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// metaFile is shared fixture metadata.
type metaFile = helpadapter.FixtureMeta

// Tool constants for the sed adapter.
const (
	toolID     = "sed"
	toolName   = "sed"
	sourceKind = "help"
	sourceRef  = "err0r Ubuntu 24.04: sed (GNU sed) 4.9 --help"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the one line tool description stored in meta.json.
	toolSummary = "Stream editor for filtering and transforming text"

	// rootIntent lists the search keywords for the root command.
	rootIntent = "sed replace substitute edit stream regex lines text files filter transform in-place"

	// maxExplanation caps the generated explanation length in runes.
	maxExplanation = 2000
)

// Adapter implements spellbook.Adapter for sed.
type Adapter struct{}

// New returns the sed spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func ID() string { return toolID }

// ID returns the stable tool identifier for the adapter.
func (a *Adapter) ID() string { return toolID }

// Index parses the committed fixtures and returns the sed result. Entries
// are derived only from files under fixtureDir; no binary is executed.
func (a *Adapter) Index(ctx context.Context, fixtureDir string) (spellbook.Result, error) {
	if err := ctx.Err(); err != nil {
		return spellbook.Result{}, err
	}
	meta, texts, err := helpadapter.LoadFixtures(fixtureDir, toolID, toolName, sourceKind, sourceRef, adapterVersion)
	if err != nil {
		return spellbook.Result{}, err
	}
	if strings.TrimSpace(meta.Version) == "" {
		return spellbook.Result{}, errors.New("sed: meta.json has empty version")
	}
	raw, ok := texts[""]
	if !ok || strings.TrimSpace(raw) == "" {
		return spellbook.Result{}, errors.New("sed: help.json is missing the root sed help text")
	}
	text := helpadapter.SanitizeHelp(raw)
	entry := buildEntry(meta, parseHelp(text))
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("sed root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}
