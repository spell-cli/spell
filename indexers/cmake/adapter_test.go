package cmake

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
		t.Fatalf("entry is missing flag -%s", name)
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
	if result.Tool.ID != "cmake" || result.Tool.Name != "cmake" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "3.28.3" {
		t.Fatalf("version = %q, want 3.28.3", result.Tool.Version)
	}
	if result.Tool.SourceKind != "help" {
		t.Fatalf("source kind = %q, want help", result.Tool.SourceKind)
	}
	if result.Tool.Summary == "" || result.Tool.SourceRef == "" || result.Tool.AdapterVersion != "1" {
		t.Fatalf("incomplete tool metadata: %+v", result.Tool)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entry count = %d, want exactly 1 root entry", len(result.Entries))
	}
	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "cmake" || len(entry.Path) != 0 {
		t.Fatalf("root identity = %q path=%v, want cmake with empty path", entry.ID, entry.Path)
	}
	if entry.Summary == "" || entry.Explanation == "" {
		t.Fatalf("entry has empty summary or explanation")
	}
	if entry.Synopsis != "cmake [options] <path-to-source>" {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 3 {
		t.Fatalf("usage lines = %d, want 3", len(entry.Usage))
	}
	if entry.Usage[2] != "cmake [options] -S <path-to-source> -B <path-to-build>" {
		t.Fatalf("third usage line = %q", entry.Usage[2])
	}
	for _, word := range []string{"configure", "build", "install", "project", "generator", "toolchain", "compile"} {
		if !containsWord(entry.Intent, word) {
			t.Fatalf("intent %q missing %q", entry.Intent, word)
		}
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if len(entry.Flags) < 65 {
		t.Fatalf("flag count = %d, want at least 65", len(entry.Flags))
	}
	if len(entry.Examples) < 3 {
		t.Fatalf("example count = %d, want at least 3", len(entry.Examples))
	}

	assertASCII(t, "tool summary", result.Tool.Summary)
	assertASCII(t, "tool source ref", result.Tool.SourceRef)
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "intent", entry.Intent)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "synopsis", entry.Synopsis)
	for _, line := range entry.Usage {
		assertASCII(t, "usage", line)
	}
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
	if _, ok := hasFlag(entry, "path-to-source"); ok {
		t.Fatal("path placeholder was indexed as an option flag")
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

func TestRepresentativeFlagsAndArgs(t *testing.T) {
	result := indexFixtures(t)
	entry := result.Entries[0]

	source := requiresFlag(t, entry, "S")
	if !source.SingleDash || source.Type != "path-to-source" || !strings.Contains(source.Description, "source directory") {
		t.Fatalf("S flag wrong: %+v", source)
	}
	buildDir := requiresFlag(t, entry, "B")
	if !buildDir.SingleDash || buildDir.Type != "path-to-build" {
		t.Fatalf("B flag wrong: %+v", buildDir)
	}
	cache := requiresFlag(t, entry, "D")
	if !cache.SingleDash || !strings.Contains(cache.Type, "var") || !strings.Contains(cache.Description, "cache") {
		t.Fatalf("D flag wrong: %+v", cache)
	}
	generator := requiresFlag(t, entry, "G")
	if !generator.SingleDash || generator.Type != "generator-name" || !strings.Contains(generator.Description, "generator") {
		t.Fatalf("G flag wrong: %+v", generator)
	}
	build := requiresFlag(t, entry, "build")
	if build.SingleDash || build.Type != "dir" || !strings.Contains(build.Description, "Build a CMake-generated") {
		t.Fatalf("build flag wrong: %+v", build)
	}
	install := requiresFlag(t, entry, "install")
	if install.SingleDash || install.Type != "dir" || !strings.Contains(install.Description, "Install a CMake-generated") {
		t.Fatalf("install flag wrong: %+v", install)
	}
	preset := requiresFlag(t, entry, "preset")
	if preset.SingleDash || preset.Type != "preset" {
		t.Fatalf("preset flag wrong: %+v", preset)
	}
	toolchain := requiresFlag(t, entry, "toolchain")
	if toolchain.SingleDash || toolchain.Type != "file" || !strings.Contains(toolchain.Description, "toolchain") {
		t.Fatalf("toolchain flag wrong: %+v", toolchain)
	}
	fresh := requiresFlag(t, entry, "fresh")
	if fresh.SingleDash || fresh.Type != "bool" || !strings.Contains(fresh.Description, "cache") {
		t.Fatalf("fresh flag wrong: %+v", fresh)
	}
	commandMode := requiresFlag(t, entry, "E")
	if !commandMode.SingleDash || commandMode.Type != "bool" || commandMode.Description != "CMake command mode." {
		t.Fatalf("E flag wrong: %+v", commandMode)
	}
	scriptMode := requiresFlag(t, entry, "P")
	if !scriptMode.SingleDash || scriptMode.Type != "file" || !strings.Contains(scriptMode.Description, "script") {
		t.Fatalf("P flag wrong: %+v", scriptMode)
	}
	help := requiresFlag(t, entry, "help")
	if help.Short != "h" || help.Type != "bool" {
		t.Fatalf("help flag wrong: %+v", help)
	}
	version := requiresFlag(t, entry, "version")
	if !strings.Contains(version.Description, "version") {
		t.Fatalf("version flag wrong: %+v", version)
	}
	dev := requiresFlag(t, entry, "Werror=dev")
	if !dev.SingleDash || dev.Type != "bool" {
		t.Fatalf("Werror=dev flag wrong: %+v", dev)
	}
	if _, ok := hasFlag(entry, "Werror=deprecated"); !ok {
		t.Fatal("Werror=deprecated flag was dropped as a duplicate")
	}

	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v, want source and existing build path args", entry.Args)
	}
	if entry.Args[0].Name != "path-to-source" || entry.Args[1].Name != "path-to-existing-build" {
		t.Fatalf("args = %+v", entry.Args)
	}
	for _, example := range entry.Examples {
		if !strings.HasPrefix(example.Command, "cmake ") {
			t.Fatalf("example command = %q, want cmake invocation", example.Command)
		}
	}
}

func TestIDCanceledContextAndMissingFixtures(t *testing.T) {
	if got := New().ID(); got != "cmake" {
		t.Fatalf("ID() = %q, want cmake", got)
	}
	if got := ID(); got != "cmake" {
		t.Fatalf("package ID() = %q, want cmake", got)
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
