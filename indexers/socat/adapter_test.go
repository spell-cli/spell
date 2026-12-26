package socat

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"spell/internal/spellbook"
)

func indexFixtures(t *testing.T) spellbook.Result {
	t.Helper()
	res, err := New().Index(context.Background(), "fixtures")
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if len(res.Entries) == 0 {
		t.Fatal("Index returned no entries")
	}
	return res
}

func hasFlag(entry spellbook.Entry, name string) (spellbook.Flag, bool) {
	for _, flag := range entry.Flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return spellbook.Flag{}, false
}

func containsWord(s, word string) bool {
	for _, field := range strings.Fields(s) {
		if field == word {
			return true
		}
	}
	return false
}

func assertASCII(t *testing.T, what, text string) {
	t.Helper()
	for _, r := range text {
		if r > 127 || (r < 32 && r != '\n') {
			t.Fatalf("%s contains non ASCII rune %q in %q", what, r, text)
		}
	}
}

func TestIndex(t *testing.T) {
	res := indexFixtures(t)
	if res.Tool.ID != "socat" || res.Tool.Name != "socat" {
		t.Fatalf("unexpected tool metadata: %+v", res.Tool)
	}
	if res.Tool.Version != "1.8.0.0" {
		t.Fatalf("version = %q, want 1.8.0.0", res.Tool.Version)
	}
	if res.Tool.SourceKind != "manpage" {
		t.Fatalf("source kind = %q, want manpage", res.Tool.SourceKind)
	}
	if !strings.Contains(res.Tool.SourceRef, "1.8.0.0") || res.Tool.AdapterVersion == "" || res.Tool.Summary == "" {
		t.Fatalf("incomplete tool metadata: %+v", res.Tool)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("entry count = %d, want exactly 1 root entry", len(res.Entries))
	}
	entry := res.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "socat" || len(entry.Path) != 0 {
		t.Fatalf("root entry id=%q path=%v", entry.ID, entry.Path)
	}
	if entry.Summary != "Multipurpose relay (SOcket CAT)" {
		t.Fatalf("summary = %q", entry.Summary)
	}
	for _, want := range []string{"connect", "relay", "tunnel", "proxy", "tcp", "udp", "unix", "socket", "ssl"} {
		if !containsWord(entry.Intent, want) {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if entry.Synopsis != "socat [options] <address> <address>" {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 3 {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if len(entry.Flags) != 37 {
		t.Fatalf("flag count = %d, want 37 socat options", len(entry.Flags))
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v, want two address arguments", entry.Args)
	}
	for i, arg := range entry.Args {
		if !arg.Required || arg.Type != "address" {
			t.Errorf("arg %d = %+v, want required address", i, arg)
		}
	}
	if entry.Args[0].Name != "address" || entry.Args[1].Name != "address2" {
		t.Fatalf("arg names = %q, %q", entry.Args[0].Name, entry.Args[1].Name)
	}
	if len(entry.Examples) == 0 {
		t.Fatal("entry has no examples")
	}
	if !strings.Contains(entry.Explanation, "establishes two bidirectional byte streams") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
	for _, flag := range entry.Flags {
		assertASCII(t, "flag "+flag.Name, flag.Description)
		assertASCII(t, "flag type "+flag.Name, flag.Type)
	}
	for _, ex := range entry.Examples {
		assertASCII(t, "example", ex.Command)
		assertASCII(t, "example description", ex.Description)
	}
}

func TestRepresentativeFlags(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	cases := []struct {
		name       string
		typ        string
		desc       string
		singleDash bool
	}{
		{"d", "bool", "increase verbosity", true},
		{"D", "bool", "analyze file descriptors", true},
		{"v", "bool", "verbose text dump", true},
		{"x", "bool", "hexadecimal dump", true},
		{"u", "bool", "unidirectional mode (left to right)", true},
		{"U", "bool", "unidirectional mode (right to left)", true},
		{"b", "size_t", "set data buffer size", true},
		{"t", "timeout", "wait seconds before closing second channel", true},
		{"T", "timeout", "total inactivity timeout", true},
		{"r", "file", "raw dump of data flowing from left to right", true},
		{"R", "file", "raw dump of data flowing from right to left", true},
		{"lf", "logfile", "log to file", true},
		{"ly", "facility", "log to syslog", true},
		{"lm", "facility", "mixed log mode", true},
		{"lp", "progname", "set the program name", true},
		{"ls", "bool", "log to stderr", true},
		{"L", "lockfile", "try to obtain lock", true},
		{"W", "lockfile", "try to obtain lock, or wait", true},
		{"s", "bool", "sloppy (continue on error)", true},
		{"4", "bool", "prefer IPv4", true},
		{"6", "bool", "prefer IPv6", true},
		{"h", "bool", "print a help text", true},
		{"hh", "bool", "list of all common address option names", true},
		{"hhh", "bool", "list of all available address option names", true},
		{"experimental", "bool", "enable experimental features", false},
		{"statistics", "bool", "output transfer statistics on exit", false},
	}
	for _, tc := range cases {
		flag, ok := hasFlag(entry, tc.name)
		if !ok {
			t.Fatalf("socat entry is missing flag %q", tc.name)
		}
		if flag.Type != tc.typ {
			t.Errorf("flag %q type = %q, want %q", tc.name, flag.Type, tc.typ)
		}
		if !strings.Contains(flag.Description, tc.desc) {
			t.Errorf("flag %q description missing %q: %q", tc.name, tc.desc, flag.Description)
		}
		if flag.SingleDash != tc.singleDash {
			t.Errorf("flag %q SingleDash = %v, want %v", tc.name, flag.SingleDash, tc.singleDash)
		}
		if strings.Contains(flag.Description, "  ") {
			t.Errorf("flag %q description is not normalized: %q", tc.name, flag.Description)
		}
	}
	dFlag, _ := hasFlag(entry, "d")
	if !dFlag.Repeatable {
		t.Errorf("d flag should be repeatable: %+v", dFlag)
	}
	for _, name := range []string{"d0", "d1", "d2", "d3", "d4"} {
		flag, ok := hasFlag(entry, name)
		if !ok {
			t.Fatalf("socat entry is missing verbosity flag %q", name)
		}
		if flag.Type != "bool" || !flag.SingleDash {
			t.Errorf("flag %q = %+v", name, flag)
		}
	}
	if flag, ok := hasFlag(entry, "?"); !ok || flag.Type != "bool" || !flag.SingleDash {
		t.Errorf("question mark help alias wrong: %+v", flag)
	}
	if _, ok := hasFlag(entry, "address-head"); ok {
		t.Error("address types were parsed as flags")
	}
}

func TestExamplesGrounded(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	var all strings.Builder
	for _, ex := range entry.Examples {
		all.WriteString(ex.Command)
		all.WriteString("\n")
	}
	text := all.String()
	for _, want := range []string{
		"socat - TCP4:example.com:80",
		"socat TCP4-LISTEN:8080 TCP4:example.com:80",
		"socat - SSL:example.com:4443,cafile=./server.crt,cert=./client.pem",
		"socat -u /tmp/readdata,seek-end=0,ignoreeof STDIO",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("examples missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "www.domain.org") || strings.Contains(text, "blackhat.org") || strings.Contains(text, "victim.org") {
		t.Fatalf("examples contain unsafe or stale hosts: %s", text)
	}
}

func TestDeterministic(t *testing.T) {
	first, err := json.Marshal(indexFixtures(t))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(indexFixtures(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("Index output is not deterministic")
	}
}

func TestExpandOptionSyntax(t *testing.T) {
	specs := expandOptionSyntax("-lf<logfile>")
	if len(specs) != 1 || specs[0].name != "lf" || specs[0].typ != "logfile" || !specs[0].singleDash {
		t.Fatalf("lf specs = %+v", specs)
	}
	specs = expandOptionSyntax("-r <file>")
	if len(specs) != 1 || specs[0].name != "r" || specs[0].typ != "file" {
		t.Fatalf("r specs = %+v", specs)
	}
	specs = expandOptionSyntax("-d0|1|2|3|4")
	if len(specs) != 5 || specs[0].name != "d0" || specs[4].name != "d4" {
		t.Fatalf("verbosity specs = %+v", specs)
	}
	specs = expandOptionSyntax("--statistics")
	if len(specs) != 1 || specs[0].name != "statistics" || specs[0].singleDash {
		t.Fatalf("long option specs = %+v", specs)
	}
}

func TestParseUsageFallback(t *testing.T) {
	help := "socat by test\nUsage:\nsocat [options] <bi-address> <bi-address>\n"
	if got := parseHelpUsage(help); got != "socat [options] <bi-address> <bi-address>" {
		t.Fatalf("help usage = %q", got)
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "socat" {
		t.Errorf("ID() = %q, want socat", got)
	}
}
