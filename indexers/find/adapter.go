// Package find indexes the GNU find command line tool into the spellbook.
//
// find has no subcommands, so the adapter produces a single root entry with
// its documented expression operators, options, tests, and actions. Index
// reads committed fixtures under the package fixtures directory and is
// deterministic and offline.
package find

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

// Tool constants for the find adapter.
const (
	toolID     = "find"
	toolName   = "find"
	sourceKind = "help"
	sourceRef  = "err0r Ubuntu 24.04: find (GNU findutils) 4.9.0 --help"

	// adapterVersion versions the fixture layout and parser behavior.
	adapterVersion = "1"

	// toolSummary is the one line tool description stored in meta.json.
	toolSummary = "Search for files in a directory hierarchy"

	// rootIntent lists the search keywords for the root command.
	rootIntent = "find search files directories names name pattern type size mtime newer prune delete exec locate filesystem recursive tree expression"

	// maxExplanation caps the generated explanation length in runes.
	maxExplanation = 2000
)

// Adapter implements spellbook.Adapter for find.
type Adapter struct{}

// New returns the find spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func ID() string { return toolID }

// ID returns the stable tool identifier for the adapter.
func (a *Adapter) ID() string { return toolID }

// Index parses the committed fixtures and returns the find result. Entries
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
		return spellbook.Result{}, errors.New("find: meta.json has empty version")
	}
	raw, ok := texts[""]
	if !ok || strings.TrimSpace(raw) == "" {
		return spellbook.Result{}, errors.New("find: help.json is missing the root find help text")
	}
	text := helpadapter.SanitizeHelp(raw)
	entry := buildEntry(meta, parseHelp(text))
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("find root: %w", err)
	}
	return spellbook.Result{Tool: meta.ToolInfo(), Entries: []spellbook.Entry{entry}}, nil
}
