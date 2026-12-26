package tcpdump

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"spell/internal/spellbook"
)

// indexFixtures runs Index once and fails the test on any error.
func indexFixtures(t *testing.T) spellbook.Result {
	t.Helper()
	result, err := New().Index(context.Background(), "fixtures")
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if len(result.Entries) == 0 {
		t.Fatal("Index returned no entries")
	}
	return result
}

// assertASCII fails the test when text contains non printable or non ASCII
// runes, which sanitized spellbook data must never contain.
func assertASCII(t *testing.T, what, text string) {
	t.Helper()
	for _, r := range text {
		if r > 127 || (r < 32 && r != '\n') {
			t.Fatalf("%s contains non ASCII rune %q in %q", what, r, text)
		}
	}
}

// hasFlag returns the named flag from an entry.
func hasFlag(entry spellbook.Entry, name string) (spellbook.Flag, bool) {
	for _, flag := range entry.Flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return spellbook.Flag{}, false
}

// requiresFlag fails the test when a representative flag is missing.
func requiresFlag(t *testing.T, entry spellbook.Entry, name string) spellbook.Flag {
	t.Helper()
	flag, ok := hasFlag(entry, name)
	if !ok {
		t.Fatalf("entry is missing option %s", name)
	}
	return flag
}

// containsWord reports whether the space separated word list contains word.
func containsWord(list, word string) bool {
	for _, field := range strings.Fields(list) {
		if field == word {
			return true
		}
	}
	return false
}

func TestIndexValidAndDeterministic(t *testing.T) {
	result := indexFixtures(t)
	if result.Tool.ID != "tcpdump" || result.Tool.Name != "tcpdump" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "4.99.4" {
		t.Fatalf("version = %q, want 4.99.4", result.Tool.Version)
	}
	if result.Tool.SourceKind != "manpage" {
		t.Fatalf("source kind = %q, want manpage", result.Tool.SourceKind)
	}
	if result.Tool.Summary != "Dump traffic on a network" {
		t.Fatalf("summary = %q", result.Tool.Summary)
	}
	if result.Tool.SourceRef == "" || result.Tool.AdapterVersion != "1" {
		t.Fatalf("incomplete tool metadata: %+v", result.Tool)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entry count = %d, want exactly 1 root entry", len(result.Entries))
	}
	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "tcpdump" || len(entry.Path) != 0 {
		t.Fatalf("root identity = %q path=%v, want tcpdump with empty path", entry.ID, entry.Path)
	}
	if entry.Summary == "" || entry.Explanation == "" {
		t.Fatal("entry has empty summary or explanation")
	}
	if !strings.Contains(strings.ToLower(entry.Explanation), "packets") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	if !strings.HasPrefix(entry.Synopsis, "tcpdump ") {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	for _, want := range []string{"[ -i interface ]", "[ expression ]", "[--count]", "[ -r file ]"} {
		if !strings.Contains(entry.Synopsis, want) {
			t.Fatalf("synopsis %q missing %q", entry.Synopsis, want)
		}
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	for _, word := range []string{"capture", "packets", "interface", "filter", "pcap", "network"} {
		if !containsWord(entry.Intent, word) {
			t.Fatalf("intent %q missing %q", entry.Intent, word)
		}
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if len(entry.Flags) < 55 {
		t.Fatalf("flag count = %d, want at least 55", len(entry.Flags))
	}
	if len(entry.Args) != 1 {
		t.Fatalf("args = %+v, want one expression argument", entry.Args)
	}
	expression := entry.Args[0]
	if expression.Name != "expression" || expression.Required || !expression.Variadic || expression.Type != "pcap-filter" {
		t.Fatalf("expression arg wrong: %+v", expression)
	}
	if len(entry.Examples) == 0 {
		t.Fatal("entry has no examples")
	}

	assertASCII(t, "tool summary", result.Tool.Summary)
	assertASCII(t, "tool source ref", result.Tool.SourceRef)
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "intent", entry.Intent)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "synopsis", entry.Synopsis)
	for _, flag := range entry.Flags {
		assertASCII(t, "flag name "+flag.Name, flag.Name)
		assertASCII(t, "flag type "+flag.Name, flag.Type)
		assertASCII(t, "flag description "+flag.Name, flag.Description)
		if flag.Description == "" {
			t.Fatalf("flag %q has empty description", flag.Name)
		}
	}
	for _, example := range entry.Examples {
		assertASCII(t, "example command", example.Command)
		assertASCII(t, "example description", example.Description)
	}

	again := indexFixtures(t)
	first, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("Index output is not deterministic")
	}
}

func TestRepresentativeFlags(t *testing.T) {
	result := indexFixtures(t)
	entry := result.Entries[0]

	iface := requiresFlag(t, entry, "interface")
	if iface.Short != "i" || iface.SingleDash || iface.Type != "interface" || !strings.Contains(iface.Description, "interface") {
		t.Fatalf("interface flag wrong: %+v", iface)
	}
	readFile := requiresFlag(t, entry, "r")
	if !readFile.SingleDash || readFile.Type != "file" || !strings.Contains(readFile.Description, "packets") {
		t.Fatalf("r flag wrong: %+v", readFile)
	}
	writeFile := requiresFlag(t, entry, "w")
	if !writeFile.SingleDash || writeFile.Type != "file" || !strings.Contains(writeFile.Description, "packets") {
		t.Fatalf("w flag wrong: %+v", writeFile)
	}
	count := requiresFlag(t, entry, "c")
	if !count.SingleDash || count.Type != "count" || !strings.Contains(count.Description, "count packets") {
		t.Fatalf("c flag wrong: %+v", count)
	}
	ascii := requiresFlag(t, entry, "A")
	if !ascii.SingleDash || ascii.Type != "bool" || !strings.Contains(ascii.Description, "ASCII") {
		t.Fatalf("A flag wrong: %+v", ascii)
	}
	hexOut := requiresFlag(t, entry, "X")
	if !hexOut.SingleDash || hexOut.Type != "bool" || hexOut.Description == "" {
		t.Fatalf("X flag wrong: %+v", hexOut)
	}
	noResolve := requiresFlag(t, entry, "n")
	if !noResolve.SingleDash || noResolve.Type != "bool" || !strings.Contains(noResolve.Description, "convert addresses") {
		t.Fatalf("n flag wrong: %+v", noResolve)
	}
	verbose := requiresFlag(t, entry, "v")
	if !verbose.SingleDash || verbose.Type != "bool" || verbose.Description == "" {
		t.Fatalf("v flag wrong: %+v", verbose)
	}
	help := requiresFlag(t, entry, "help")
	if help.Short != "h" || help.SingleDash || help.Type != "bool" || !strings.Contains(help.Description, "usage") {
		t.Fatalf("help flag wrong: %+v", help)
	}
	version := requiresFlag(t, entry, "version")
	if version.SingleDash || version.Type != "bool" || !strings.Contains(version.Description, "version") {
		t.Fatalf("version flag wrong: %+v", version)
	}
	snapshot := requiresFlag(t, entry, "snapshot-length")
	if snapshot.Short != "s" || snapshot.SingleDash || snapshot.Type != "snaplen" {
		t.Fatalf("snapshot-length flag wrong: %+v", snapshot)
	}
	buffer := requiresFlag(t, entry, "buffer-size")
	if buffer.Short != "B" || buffer.SingleDash || buffer.Type != "buffer_size" {
		t.Fatalf("buffer-size flag wrong: %+v", buffer)
	}
	countLong := requiresFlag(t, entry, "count")
	if countLong.SingleDash || countLong.Type != "bool" || !strings.Contains(countLong.Description, "packet count") {
		t.Fatalf("count flag wrong: %+v", countLong)
	}
	if _, ok := hasFlag(entry, "immediate-mode"); !ok {
		t.Fatal("immediate-mode flag is missing")
	}
	if _, ok := hasFlag(entry, "time-stamp-precision"); !ok {
		t.Fatal("time-stamp-precision flag is missing")
	}
	number := requiresFlag(t, entry, "number")
	if number.Short != "#" || number.SingleDash || number.Type != "bool" {
		t.Fatalf("number flag wrong: %+v", number)
	}
}

func TestExamplesUseSafePlaceholders(t *testing.T) {
	result := indexFixtures(t)
	entry := result.Entries[0]
	hasInterface := false
	hasPort80 := false
	for _, example := range entry.Examples {
		if strings.Contains(example.Command, "<interface>") {
			hasInterface = true
		}
		if strings.Contains(example.Command, "port 80") {
			hasPort80 = true
		}
	}
	if !hasInterface {
		t.Fatal("examples do not include an <interface> placeholder invocation")
	}
	if !hasPort80 {
		t.Fatal("examples do not include a port 80 capture")
	}
}

func TestIDCanceledContextAndMissingFixtures(t *testing.T) {
	if got := New().ID(); got != "tcpdump" {
		t.Fatalf("ID() = %q, want tcpdump", got)
	}
	if got := ID(); got != "tcpdump" {
		t.Fatalf("package ID() = %q, want tcpdump", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New().Index(ctx, "fixtures"); err == nil {
		t.Fatal("Index on a canceled context should fail")
	}
	if _, err := New().Index(context.Background(), t.TempDir()); err == nil {
		t.Fatal("Index without fixtures should fail")
	}
}
