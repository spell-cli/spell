package nmap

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
	if result.Tool.ID != "nmap" || result.Tool.Name != "nmap" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "7.94SVN" {
		t.Fatalf("version = %q, want 7.94SVN", result.Tool.Version)
	}
	if result.Tool.SourceKind != "manpage" {
		t.Fatalf("source kind = %q, want manpage", result.Tool.SourceKind)
	}
	if result.Tool.Summary != "Network exploration tool and security / port scanner" {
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
	if entry.ID != "nmap" || len(entry.Path) != 0 {
		t.Fatalf("root identity = %q path=%v, want nmap with empty path", entry.ID, entry.Path)
	}
	if entry.Summary == "" || entry.Explanation == "" {
		t.Fatal("entry has empty summary or explanation")
	}
	if !strings.Contains(entry.Explanation, "network exploration") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	if entry.Synopsis != "nmap [Scan Type(s)] [Options] {target specification}" {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	for _, word := range []string{"scan", "ports", "host", "network", "service", "version", "script", "vuln", "firewall"} {
		if !containsWord(entry.Intent, word) {
			t.Fatalf("intent %q missing %q", entry.Intent, word)
		}
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if len(entry.Flags) < 100 {
		t.Fatalf("flag count = %d, want at least 100", len(entry.Flags))
	}
	if len(entry.Args) != 1 {
		t.Fatalf("args = %+v, want one target argument", entry.Args)
	}
	target := entry.Args[0]
	if target.Name != "target" || !target.Required || !target.Variadic || target.Type != "target specification" {
		t.Fatalf("target arg wrong: %+v", target)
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

	ports := requiresFlag(t, entry, "p")
	if !ports.SingleDash || ports.Type != "ports" || !strings.Contains(ports.Description, "ports") {
		t.Fatalf("p flag wrong: %+v", ports)
	}
	script := requiresFlag(t, entry, "script")
	if script.SingleDash || script.Type != "scripts" || !strings.Contains(script.Description, "script") {
		t.Fatalf("script flag wrong: %+v", script)
	}
	scriptArgs := requiresFlag(t, entry, "script-args")
	if scriptArgs.SingleDash || scriptArgs.Type != "args" {
		t.Fatalf("script-args flag wrong: %+v", scriptArgs)
	}
	scriptHelp := requiresFlag(t, entry, "script-help")
	if scriptHelp.SingleDash || scriptHelp.Type != "scripts" {
		t.Fatalf("script-help flag wrong: %+v", scriptHelp)
	}
	syn := requiresFlag(t, entry, "sS")
	if !syn.SingleDash || syn.Type != "bool" || !strings.Contains(syn.Description, "SYN scan") {
		t.Fatalf("sS flag wrong: %+v", syn)
	}
	version := requiresFlag(t, entry, "sV")
	if !version.SingleDash || version.Type != "bool" || version.Description == "" {
		t.Fatalf("sV flag wrong: %+v", version)
	}
	aggressive := requiresFlag(t, entry, "A")
	if !aggressive.SingleDash || aggressive.Type != "bool" || aggressive.Description == "" {
		t.Fatalf("A flag wrong: %+v", aggressive)
	}
	osDetect := requiresFlag(t, entry, "O")
	if !osDetect.SingleDash || osDetect.Type != "bool" || !strings.Contains(osDetect.Description, "OS") {
		t.Fatalf("O flag wrong: %+v", osDetect)
	}
	xmlOut := requiresFlag(t, entry, "oX")
	if !xmlOut.SingleDash || xmlOut.Type != "file" || !strings.Contains(xmlOut.Description, "XML") {
		t.Fatalf("oX flag wrong: %+v", xmlOut)
	}
	inputList := requiresFlag(t, entry, "iL")
	if !inputList.SingleDash || inputList.Type != "file" || !strings.Contains(inputList.Description, "inputfilename") {
		t.Fatalf("iL flag wrong: %+v", inputList)
	}
	timing := requiresFlag(t, entry, "T")
	if !timing.SingleDash || timing.Type != "template" || timing.Description == "" {
		t.Fatalf("T flag wrong: %+v", timing)
	}
	exclude := requiresFlag(t, entry, "exclude")
	if exclude.SingleDash || exclude.Type != "hosts" || !strings.Contains(exclude.Description, "excluded") {
		t.Fatalf("exclude flag wrong: %+v", exclude)
	}
	topPorts := requiresFlag(t, entry, "top-ports")
	if topPorts.SingleDash || topPorts.Type != "count" {
		t.Fatalf("top-ports flag wrong: %+v", topPorts)
	}
	reason := requiresFlag(t, entry, "reason")
	if reason.SingleDash || reason.Type != "bool" || reason.Description == "" {
		t.Fatalf("reason flag wrong: %+v", reason)
	}
	open := requiresFlag(t, entry, "open")
	if open.SingleDash || open.Type != "bool" || open.Description == "" {
		t.Fatalf("open flag wrong: %+v", open)
	}
	packetTrace := requiresFlag(t, entry, "packet-trace")
	if packetTrace.SingleDash || packetTrace.Type != "bool" || packetTrace.Description == "" {
		t.Fatalf("packet-trace flag wrong: %+v", packetTrace)
	}
	help := requiresFlag(t, entry, "help")
	if help.Short != "h" || help.Type != "bool" {
		t.Fatalf("help flag wrong: %+v", help)
	}
	ver := requiresFlag(t, entry, "version")
	if ver.Short != "V" || ver.Type != "bool" || !strings.Contains(ver.Description, "version") {
		t.Fatalf("version flag wrong: %+v", ver)
	}
}

func TestExamplesUseSafePlaceholders(t *testing.T) {
	result := indexFixtures(t)
	entry := result.Entries[0]
	for _, example := range entry.Examples {
		if !strings.Contains(example.Command, "<target>") {
			t.Fatalf("example command %q uses no safe placeholder target", example.Command)
		}
		lower := strings.ToLower(example.Command)
		if strings.Contains(lower, "scanme.nmap.org") || strings.Contains(lower, "microsoft.com") ||
			strings.Contains(lower, "198.116.") || strings.Contains(lower, "216.163.") {
			t.Fatalf("example command %q references a third-party host", example.Command)
		}
	}
}

func TestIDCanceledContextAndMissingFixtures(t *testing.T) {
	if got := New().ID(); got != "nmap" {
		t.Fatalf("ID() = %q, want nmap", got)
	}
	if got := ID(); got != "nmap" {
		t.Fatalf("package ID() = %q, want nmap", got)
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
