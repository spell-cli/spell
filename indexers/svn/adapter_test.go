package svn

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"spell/internal/spellbook"
)

// requiredSubcommands lists every subcommand documented by svn help.
var requiredSubcommands = []string{
	"add", "auth", "blame", "cat", "changelist", "checkout", "cleanup",
	"commit", "copy", "delete", "diff", "export", "help", "import", "info",
	"list", "lock", "log", "merge", "mergeinfo", "mkdir", "move", "patch",
	"propdel", "propedit", "propget", "proplist", "propset", "relocate",
	"resolve", "resolved", "revert", "status", "switch", "unlock", "update",
	"upgrade",
}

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

func findEntry(t *testing.T, res spellbook.Result, id string) spellbook.Entry {
	t.Helper()
	for _, e := range res.Entries {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("entry %q not found", id)
	return spellbook.Entry{}
}

func findFlag(e spellbook.Entry, name string) (spellbook.Flag, bool) {
	for _, f := range e.Flags {
		if f.Name == name {
			return f, true
		}
	}
	return spellbook.Flag{}, false
}

func findArg(e spellbook.Entry, name string) (spellbook.Arg, bool) {
	for _, a := range e.Args {
		if a.Name == name {
			return a, true
		}
	}
	return spellbook.Arg{}, false
}

func hasHint(e spellbook.Entry, hint string) bool {
	for _, h := range e.RiskHints {
		if h == hint {
			return true
		}
	}
	return false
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
			t.Fatalf("%s contains non-ASCII rune %q in %q", what, r, text)
		}
	}
}

func TestIndex(t *testing.T) {
	res := indexFixtures(t)
	tool := res.Tool
	if tool.ID != "svn" || tool.Name != "svn" {
		t.Fatalf("unexpected tool metadata: %+v", tool)
	}
	if tool.Version != "1.14.3" {
		t.Errorf("version = %q, want 1.14.3", tool.Version)
	}
	if tool.SourceKind != "help" {
		t.Errorf("source kind = %q, want help", tool.SourceKind)
	}
	if tool.SourceRef == "" || tool.AdapterVersion != "1" || tool.Summary == "" {
		t.Fatalf("incomplete tool metadata: %+v", tool)
	}
	if len(res.Entries) != 38 {
		t.Fatalf("entry count = %d, want 38 (root plus 37 subcommands)", len(res.Entries))
	}

	ids := make(map[string]bool, len(res.Entries))
	paths := make(map[string]bool, len(res.Entries))
	for _, e := range res.Entries {
		if err := e.Validate(); err != nil {
			t.Errorf("entry %s: validate: %v", e.ID, err)
		}
		if ids[e.ID] {
			t.Errorf("duplicate entry id %q", e.ID)
		}
		ids[e.ID] = true
		pathKey := strings.Join(e.Path, " ")
		if paths[pathKey] {
			t.Errorf("duplicate entry path %q", pathKey)
		}
		paths[pathKey] = true
		if e.Tool != "svn" {
			t.Errorf("entry %s tool = %q, want svn", e.ID, e.Tool)
		}
		if e.Summary == "" || e.Explanation == "" || e.Intent == "" {
			t.Errorf("entry %s has empty summary, explanation, or intent", e.ID)
		}
		if e.SourceRef != "fixture:svn" {
			t.Errorf("entry %s source ref = %q, want fixture:svn", e.ID, e.SourceRef)
		}
		if len(e.Usage) == 0 || e.Synopsis == "" {
			t.Errorf("entry %s has no usage or synopsis", e.ID)
		}
		assertASCII(t, e.ID+" summary", e.Summary)
		assertASCII(t, e.ID+" explanation", e.Explanation)
		assertASCII(t, e.ID+" intent", e.Intent)
		assertASCII(t, e.ID+" synopsis", e.Synopsis)
		for _, u := range e.Usage {
			assertASCII(t, e.ID+" usage", u)
		}
		for _, f := range e.Flags {
			if f.Name == "" || strings.HasPrefix(f.Name, "-") || strings.ContainsAny(f.Name, " \t\n") {
				t.Errorf("entry %s has invalid flag name %q", e.ID, f.Name)
			}
			if f.Description == "" {
				t.Errorf("entry %s flag %s has empty description", e.ID, f.Name)
			}
			assertASCII(t, e.ID+" flag "+f.Name, f.Description)
		}
		for _, a := range e.Args {
			assertASCII(t, e.ID+" arg "+a.Name, a.Name)
		}
		for _, ex := range e.Examples {
			if !strings.HasPrefix(ex.Command, "svn ") {
				t.Errorf("entry %s example %q does not start with svn", e.ID, ex.Command)
			}
			assertASCII(t, e.ID+" example", ex.Command)
			assertASCII(t, e.ID+" example description", ex.Description)
		}
	}

	root := findEntry(t, res, "svn")
	if len(root.Path) != 0 {
		t.Errorf("root path = %v, want empty", root.Path)
	}
	if root.Summary != "Subversion command-line client" {
		t.Errorf("root summary = %q", root.Summary)
	}
	if root.Synopsis != "svn <subcommand> [options] [args]" {
		t.Errorf("root synopsis = %q", root.Synopsis)
	}
	if len(root.Usage) != 1 || root.Usage[0] != root.Synopsis {
		t.Errorf("root usage = %v", root.Usage)
	}
	if !strings.Contains(root.Explanation, "Subversion") {
		t.Errorf("root explanation = %q", root.Explanation)
	}
	for _, want := range []string{"version", "control", "repository", "commit", "checkout"} {
		if !containsWord(root.Intent, want) {
			t.Errorf("root intent %q missing %q", root.Intent, want)
		}
	}

	for _, cmd := range requiredSubcommands {
		e := findEntry(t, res, spellbook.NewID("svn", cmd))
		if len(e.Path) != 1 || e.Path[0] != cmd {
			t.Errorf("entry %s path = %v, want [%s]", e.ID, e.Path, cmd)
		}
		if e.Summary == "" || e.Synopsis == "" || len(e.Usage) == 0 {
			t.Errorf("entry %s is missing summary, synopsis, or usage", e.ID)
		}
	}
}

func TestRepresentativeCommands(t *testing.T) {
	res := indexFixtures(t)

	add := findEntry(t, res, "svn:add")
	if add.Summary != "Put new files and directories under version control." {
		t.Errorf("add summary = %q", add.Summary)
	}
	if add.Synopsis != "add PATH..." {
		t.Errorf("add synopsis = %q, want add PATH...", add.Synopsis)
	}
	if f, ok := findFlag(add, "depth"); !ok || f.Type != "string" || f.Description != "limit operation by depth ARG ('empty', 'files', 'immediates', or 'infinity')" {
		t.Errorf("add depth flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(add, "quiet"); !ok || f.Short != "q" || f.Type != "bool" {
		t.Errorf("add quiet flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(add, "force"); !ok || f.Type != "bool" {
		t.Errorf("add force flag = %+v, ok=%v", f, ok)
	}
	if a, ok := findArg(add, "PATH"); !ok || !a.Required || !a.Variadic {
		t.Errorf("add PATH arg = %+v, ok=%v", a, ok)
	}
	if len(add.RiskHints) != 0 {
		t.Errorf("add risk hints = %v, want none", add.RiskHints)
	}

	del := findEntry(t, res, "svn:delete")
	if del.Summary != "Remove files and directories from version control." {
		t.Errorf("delete summary = %q", del.Summary)
	}
	if del.Synopsis != "delete PATH..." {
		t.Errorf("delete synopsis = %q, want delete PATH...", del.Synopsis)
	}
	if !containsString(del.Usage, "delete URL...") {
		t.Errorf("delete usage = %v, want delete URL... alternative", del.Usage)
	}
	if f, ok := findFlag(del, "message"); !ok || f.Short != "m" || f.Type != "string" || f.Description != "specify log message ARG" {
		t.Errorf("delete message flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(del, "keep-local"); !ok || f.Type != "bool" {
		t.Errorf("delete keep-local flag = %+v, ok=%v", f, ok)
	}
	if a, ok := findArg(del, "PATH"); !ok || !a.Required || !a.Variadic {
		t.Errorf("delete PATH arg = %+v, ok=%v", a, ok)
	}
	if a, ok := findArg(del, "URL"); !ok || !a.Required || !a.Variadic {
		t.Errorf("delete URL arg = %+v, ok=%v", a, ok)
	}
	if !hasHint(del, "destructive") {
		t.Error("delete is missing the destructive risk hint")
	}

	revert := findEntry(t, res, "svn:revert")
	if !strings.Contains(revert.Summary, "Restore pristine working copy state") {
		t.Errorf("revert summary = %q", revert.Summary)
	}
	if revert.Synopsis != "revert PATH..." {
		t.Errorf("revert synopsis = %q", revert.Synopsis)
	}
	if f, ok := findFlag(revert, "recursive"); !ok || f.Short != "R" || f.Type != "bool" {
		t.Errorf("revert recursive flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(revert, "remove-added"); !ok || f.Type != "bool" {
		t.Errorf("revert remove-added flag = %+v, ok=%v", f, ok)
	}
	if !hasHint(revert, "destructive") {
		t.Error("revert is missing the destructive risk hint")
	}
	if a, ok := findArg(revert, "PATH"); !ok || !a.Required || !a.Variadic {
		t.Errorf("revert PATH arg = %+v, ok=%v", a, ok)
	}

	commit := findEntry(t, res, "svn:commit")
	if commit.Summary != "Send changes from your working copy to the repository." {
		t.Errorf("commit summary = %q", commit.Summary)
	}
	if f, ok := findFlag(commit, "message"); !ok || f.Short != "m" || f.Type != "string" {
		t.Errorf("commit message flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(commit, "file"); !ok || f.Short != "F" || f.Type != "string" {
		t.Errorf("commit file flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(commit, "quiet"); !ok || f.Short != "q" || f.Type != "bool" {
		t.Errorf("commit quiet flag = %+v, ok=%v", f, ok)
	}
	if _, ok := findFlag(commit, "force"); ok {
		t.Error("commit must not document a force flag")
	}
	if a, ok := findArg(commit, "PATH"); !ok || a.Required || !a.Variadic {
		t.Errorf("commit PATH arg = %+v, ok=%v", a, ok)
	}
	if hasHint(commit, "destructive") {
		t.Error("commit must not carry the destructive hint")
	}

	logEntry := findEntry(t, res, "svn:log")
	if f, ok := findFlag(logEntry, "limit"); !ok || f.Short != "l" || f.Type != "int" {
		t.Errorf("log limit flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(logEntry, "revision"); !ok || f.Short != "r" || f.Type != "string" {
		t.Errorf("log revision flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(logEntry, "search"); !ok || !strings.Contains(f.Description, "search pattern") {
		t.Errorf("log search flag = %+v, ok=%v", f, ok)
	}
	if len(logEntry.Examples) == 0 || logEntry.Examples[0].Command != "svn log -l 5 -v" {
		t.Errorf("log examples = %+v", logEntry.Examples)
	}
	if !containsString(logEntry.Usage, "log URL[@REV] [PATH...]") {
		t.Errorf("log usage = %v", logEntry.Usage)
	}

	status := findEntry(t, res, "svn:status")
	if f, ok := findFlag(status, "show-updates"); !ok || f.Short != "u" || f.Type != "bool" {
		t.Errorf("status show-updates flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(status, "verbose"); !ok || f.Short != "v" || f.Type != "bool" {
		t.Errorf("status verbose flag = %+v, ok=%v", f, ok)
	}
	if a, ok := findArg(status, "PATH"); !ok || a.Required || !a.Variadic {
		t.Errorf("status PATH arg = %+v, ok=%v", a, ok)
	}
	if len(status.Examples) < 4 || status.Examples[0].Command != "svn status wc" {
		t.Errorf("status examples = %+v", status.Examples)
	}

	cleanup := findEntry(t, res, "svn:cleanup")
	if f, ok := findFlag(cleanup, "remove-unversioned"); !ok || f.Type != "bool" {
		t.Errorf("cleanup remove-unversioned flag = %+v, ok=%v", f, ok)
	}
	if !hasHint(cleanup, "destructive") {
		t.Error("cleanup is missing the destructive risk hint")
	}
	if !containsString(cleanup.Usage, "cleanup --remove-ignored [WCPATH...]") {
		t.Errorf("cleanup usage = %v", cleanup.Usage)
	}

	changelist := findEntry(t, res, "svn:changelist")
	if changelist.Summary != "Associate (or dissociate) changelist CLNAME with the named files." {
		t.Errorf("changelist summary = %q", changelist.Summary)
	}
	if f, ok := findFlag(changelist, "changelist"); !ok || f.Type != "string" {
		t.Errorf("changelist changelist flag = %+v, ok=%v", f, ok)
	}
	if a, ok := findArg(changelist, "CLNAME"); !ok || !a.Required {
		t.Errorf("changelist CLNAME arg = %+v, ok=%v", a, ok)
	}
	if a, ok := findArg(changelist, "PATH"); !ok || !a.Required || !a.Variadic {
		t.Errorf("changelist PATH arg = %+v, ok=%v", a, ok)
	}

	helpEntry := findEntry(t, res, "svn:help")
	if helpEntry.Synopsis != "help [SUBCOMMAND...]" {
		t.Errorf("help synopsis = %q", helpEntry.Synopsis)
	}
	if f, ok := findFlag(helpEntry, "verbose"); !ok || f.Short != "v" || f.Type != "bool" {
		t.Errorf("help verbose flag = %+v, ok=%v", f, ok)
	}
	if a, ok := findArg(helpEntry, "SUBCOMMAND"); !ok || a.Required || !a.Variadic {
		t.Errorf("help SUBCOMMAND arg = %+v, ok=%v", a, ok)
	}

	auth := findEntry(t, res, "svn:auth")
	if f, ok := findFlag(auth, "remove"); !ok || f.Type != "bool" {
		t.Errorf("auth remove flag = %+v, ok=%v", f, ok)
	}
	if a, ok := findArg(auth, "PATTERN"); !ok || !a.Variadic {
		t.Errorf("auth PATTERN arg = %+v, ok=%v", a, ok)
	}

	for _, cmd := range []string{"cleanup", "propdel"} {
		if !hasHint(findEntry(t, res, spellbook.NewID("svn", cmd)), "destructive") {
			t.Errorf("%s is missing the destructive risk hint", cmd)
		}
	}
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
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

func TestMissingFixtures(t *testing.T) {
	if _, err := New().Index(context.Background(), t.TempDir()); err == nil {
		t.Fatal("Index on an empty fixture directory must fail")
	}
}

func TestParseFlagSpec(t *testing.T) {
	cases := []struct {
		spec  string
		name  string
		short string
		typ   string
	}{
		{"--depth ARG", "depth", "", "string"},
		{"-N [--non-recursive]", "non-recursive", "N", "bool"},
		{"-r [--revision] ARG", "revision", "r", "string"},
		{"--changelist [--cl] ARG", "changelist", "", "string"},
		{"-m [--message] ARG", "message", "m", "string"},
		{"-l [--limit] ARG", "limit", "l", "int"},
		{"--strip ARG", "strip", "", "int"},
		{"--force", "force", "", "bool"},
	}
	for _, tc := range cases {
		f, ok := parseFlagSpec(tc.spec)
		if !ok {
			t.Errorf("parseFlagSpec(%q) failed", tc.spec)
			continue
		}
		if f.Name != tc.name || f.Short != tc.short || f.Type != tc.typ {
			t.Errorf("parseFlagSpec(%q) = %+v, want name=%s short=%s type=%s", tc.spec, f, tc.name, tc.short, tc.typ)
		}
		if f.SingleDash {
			t.Errorf("parseFlagSpec(%q) must not set SingleDash", tc.spec)
		}
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "svn" {
		t.Errorf("ID() = %q, want svn", got)
	}
}
