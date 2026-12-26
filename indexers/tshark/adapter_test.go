package tshark

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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

// assertASCII fails the test when text contains non-ASCII or control runes.
func assertASCII(t *testing.T, what, text string) {
	t.Helper()
	for _, r := range text {
		if r > 127 || (r < 32 && r != '\n') {
			t.Fatalf("%s contains non ASCII rune %q in %q", what, r, text)
		}
	}
}

func TestIndexValidAndDeterministic(t *testing.T) {
	if got := New().ID(); got != "tshark" {
		t.Fatalf("ID = %q, want tshark", got)
	}
	result := indexFixtures(t)
	if result.Tool.ID != "tshark" || result.Tool.Name != "tshark" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "4.2.2" {
		t.Fatalf("version = %q, want 4.2.2", result.Tool.Version)
	}
	if result.Tool.SourceKind != "manpage" {
		t.Fatalf("source kind = %q, want manpage", result.Tool.SourceKind)
	}
	if result.Tool.SourceRef == "" || !strings.Contains(result.Tool.SourceRef, "4.2.2") {
		t.Fatalf("source ref = %q, want pinned 4.2.2", result.Tool.SourceRef)
	}
	if result.Tool.AdapterVersion != "1" {
		t.Fatalf("adapter version = %q, want 1", result.Tool.AdapterVersion)
	}
	if result.Tool.Summary != "Dump and analyze network traffic" {
		t.Fatalf("tool summary = %q", result.Tool.Summary)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entry count = %d, want 1", len(result.Entries))
	}

	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "tshark" || entry.Tool != "tshark" {
		t.Fatalf("entry id/tool = %q/%q", entry.ID, entry.Tool)
	}
	if len(entry.Path) != 0 {
		t.Fatalf("root entry path = %v, want empty", entry.Path)
	}
	if entry.Summary == "" || entry.Explanation == "" {
		t.Fatalf("empty summary or explanation: %q / %q", entry.Summary, entry.Explanation)
	}
	if entry.Synopsis == "" || len(entry.Usage) == 0 {
		t.Fatalf("missing usage/synopsis: %q / %v", entry.Synopsis, entry.Usage)
	}
	if len(entry.Flags) < 60 {
		t.Fatalf("flag count = %d, want comprehensive option list", len(entry.Flags))
	}
	for _, flag := range entry.Flags {
		if strings.TrimSpace(flag.Description) == "" {
			t.Fatalf("flag %q has an empty description", flag.Name)
		}
		if strings.TrimSpace(flag.Name) == "" || strings.HasPrefix(flag.Name, "-") {
			t.Fatalf("invalid flag name %q", flag.Name)
		}
		assertASCII(t, "flag "+flag.Name, flag.Description)
	}
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
	assertASCII(t, "synopsis", entry.Synopsis)
	for _, usage := range entry.Usage {
		assertASCII(t, "usage", usage)
	}
	for _, example := range entry.Examples {
		assertASCII(t, "example", example.Command)
		assertASCII(t, "example description", example.Description)
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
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
	entry := indexFixtures(t).Entries[0]

	for _, want := range []string{"capture", "packets", "pcap", "filter", "display", "fields", "http", "dns", "tls"} {
		if !containsWord(entry.Intent, want) {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}

	checks := []struct {
		name  string
		short string
	}{
		{"interface", "i"},
		{"display-filter", "Y"},
		{"read-file", "r"},
		{"read-filter", "R"},
		{"snapshot-length", "s"},
		{"autostop", "a"},
		{"ring-buffer", "b"},
		{"buffer-size", "B"},
		{"list-interfaces", "D"},
		{"monitor-mode", "I"},
		{"no-promiscuous-mode", "p"},
		{"print", "P"},
		{"help", "h"},
		{"version", "v"},
	}
	for _, check := range checks {
		flag, ok := hasFlag(entry, check.name)
		if !ok {
			t.Fatalf("missing flag %q", check.name)
		}
		if flag.Short != check.short {
			t.Fatalf("flag %q short = %q, want %q", check.name, flag.Short, check.short)
		}
		if flag.Description == "" {
			t.Fatalf("flag %q has an empty description", check.name)
		}
	}
	for _, name := range []string{"f", "e", "T", "E", "z", "w", "d", "j", "J", "G", "X", "x", "A", "2"} {
		flag, ok := hasFlag(entry, name)
		if !ok {
			t.Fatalf("missing short option flag %q", name)
		}
		if flag.Description == "" {
			t.Fatalf("short flag %q has an empty description", name)
		}
	}
	for _, name := range []string{
		"capture-comment",
		"export-objects",
		"export-tls-session-keys",
		"hexdump",
		"elastic-mapping-filter",
		"print-timers",
		"log-level",
		"log-file",
		"temp-dir",
		"color",
	} {
		if _, ok := hasFlag(entry, name); !ok {
			t.Fatalf("missing long flag %q", name)
		}
	}
}

func TestExamplesGroundedAndFlagsExist(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	if len(entry.Examples) < 5 {
		t.Fatalf("example count = %d, want documented examples", len(entry.Examples))
	}
	joined := ""
	for _, example := range entry.Examples {
		if !strings.HasPrefix(example.Command, "tshark ") {
			t.Fatalf("example %q does not start with tshark", example.Command)
		}
		if example.Description == "" {
			t.Fatalf("example %q has no description", example.Command)
		}
		joined += example.Command + "\n"
	}
	if !strings.Contains(joined, "<interface>") || !strings.Contains(joined, "example.com") {
		t.Fatalf("examples should use <interface> and example.com placeholders:\n%s", joined)
	}
	validateExampleFlags(t, entry, entry.Examples)
}

func validateExampleFlags(t *testing.T, entry spellbook.Entry, examples []spellbook.Example) {
	t.Helper()
	for _, example := range examples {
		fields := strings.Fields(example.Command)
		if len(fields) < 2 {
			t.Fatalf("example %q has no arguments", example.Command)
		}
		for _, token := range fields[1:] {
			switch {
			case strings.HasPrefix(token, "--"):
				name := strings.TrimPrefix(token, "--")
				if idx := strings.IndexByte(name, '='); idx >= 0 {
					name = name[:idx]
				}
				if _, ok := hasFlag(entry, name); !ok {
					t.Fatalf("example %q uses unknown long flag %q", example.Command, name)
				}
			case strings.HasPrefix(token, "-") && len(token) > 1:
				for _, r := range strings.TrimPrefix(token, "-") {
					if !hasShortOrName(entry, string(r)) {
						t.Fatalf("example %q uses unknown short flag %q", example.Command, string(r))
					}
				}
			}
		}
	}
}

func hasShortOrName(entry spellbook.Entry, token string) bool {
	for _, flag := range entry.Flags {
		if flag.Name == token || flag.Short == token {
			return true
		}
	}
	return false
}

func TestFixturesSanitized(t *testing.T) {
	for _, name := range []string{"meta.json", "help.json", "examples.json", "man.txt"} {
		data, err := os.ReadFile(filepath.Join("fixtures", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if bytes.Contains(data, []byte("\r")) {
			t.Fatalf("%s contains CR characters", name)
		}
		for _, b := range data {
			if b > 127 || (b < 32 && b != '\n') {
				t.Fatalf("%s contains non-ASCII or control byte %d", name, b)
			}
		}
	}
}

func TestParseHelp(t *testing.T) {
	text := "TShark (Wireshark) 4.2.2\n" +
		"Dump and analyze network traffic.\n\n" +
		"Usage: tshark [options] ...\n\n" +
		"Capture interface:\n" +
		"  -i <interface>, --interface <interface>\n" +
		"                           name or idx of interface\n" +
		"  -f <capture filter>      packet filter in libpcap filter syntax\n" +
		"  -p, --no-promiscuous-mode\n" +
		"                           don't capture in promiscuous mode\n" +
		"  --time-stamp-type <type> timestamp method for interface\n" +
		"  -T pdml|ps|json|fields\n" +
		"                           format of text output\n" +
		"  -a <autostop cond.> ..., --autostop <autostop cond.> ...\n"
	help := parseHelp(text)
	if help.synopsis != "tshark [options] ..." {
		t.Fatalf("synopsis = %q", help.synopsis)
	}
	if len(help.usage) != 1 || help.usage[0] != "tshark [options] ..." {
		t.Fatalf("usage = %v", help.usage)
	}
	wantNames := []string{"interface", "f", "no-promiscuous-mode", "time-stamp-type", "T", "autostop"}
	if len(help.flags) != len(wantNames) {
		t.Fatalf("parsed %d flags, want %d: %+v", len(help.flags), len(wantNames), help.flags)
	}
	for i, want := range wantNames {
		if help.flags[i].Name != want {
			t.Fatalf("flag %d name = %q, want %q", i, help.flags[i].Name, want)
		}
	}
	if help.flags[0].Short != "i" || help.flags[0].Type != "interface" {
		t.Fatalf("interface flag parsed wrong: %+v", help.flags[0])
	}
	if help.flags[0].Description != "name or idx of interface" {
		t.Fatalf("interface description = %q", help.flags[0].Description)
	}
	if help.flags[4].Description != "format of text output" {
		t.Fatalf("T description = %q", help.flags[4].Description)
	}
	if help.flags[5].Short != "a" {
		t.Fatalf("autostop flag parsed wrong: %+v", help.flags[5])
	}
}

func TestParseManFlags(t *testing.T) {
	text := "DESCRIPTION\n" +
		"       TShark is a network protocol analyzer.\n\n" +
		"OPTIONS\n" +
		"       -a|--autostop  <capture autostop condition>\n\n" +
		"           Stop after the specified condition.\n\n" +
		"       -f  <capture filter>\n" +
		"           Set the capture filter expression.\n\n" +
		"       --print-timers\n" +
		"           Output JSON containing elapsed times for each pass.\n\n" +
		"       -z  <statistics>\n" +
		"           Show statistics.\n\n" +
		"       -z help\n" +
		"           Duplicate z entry that must be deduplicated.\n\n" +
		"CAPTURE FILTER SYNTAX\n" +
		"       -x ignored option after the section.\n"
	flags := parseManFlags(text)
	if len(flags) != 4 {
		t.Fatalf("parsed %d man flags, want 4: %+v", len(flags), flags)
	}
	if flags[0].Name != "autostop" || flags[0].Short != "a" {
		t.Fatalf("autostop parsed wrong: %+v", flags[0])
	}
	if !strings.Contains(flags[0].Description, "Stop after the specified condition") {
		t.Fatalf("autostop description = %q", flags[0].Description)
	}
	if flags[1].Name != "f" || flags[1].Type != "capture filter" {
		t.Fatalf("capture filter parsed wrong: %+v", flags[1])
	}
	if flags[2].Name != "print-timers" || flags[2].Description == "" {
		t.Fatalf("print-timers parsed wrong: %+v", flags[2])
	}
	if flags[3].Name != "z" || flags[3].Description != "Show statistics." {
		t.Fatalf("z flag parsed wrong: %+v", flags[3])
	}
	if !strings.HasPrefix(parseManDescription(text), "TShark is a network protocol analyzer.") {
		t.Fatalf("description parse failed: %q", parseManDescription(text))
	}
}

// hasFlag reports whether the entry defines the named flag.
func hasFlag(entry spellbook.Entry, name string) (spellbook.Flag, bool) {
	for _, flag := range entry.Flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return spellbook.Flag{}, false
}

// containsWord reports whether the space separated keyword string contains
// the given word.
func containsWord(s, word string) bool {
	for _, field := range strings.Fields(s) {
		if field == word {
			return true
		}
	}
	return false
}
