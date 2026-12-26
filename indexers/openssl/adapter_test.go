package openssl

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"spell/internal/spellbook"
)

// requiredCommands lists every standard command in the captured
// "openssl help" output.
var requiredCommands = []string{
	"asn1parse", "ca", "ciphers", "cmp", "cms", "crl", "crl2pkcs7", "dgst",
	"dhparam", "dsa", "dsaparam", "ec", "ecparam", "enc", "engine", "errstr",
	"fipsinstall", "gendsa", "genpkey", "genrsa", "help", "info", "kdf",
	"list", "mac", "nseq", "ocsp", "passwd", "pkcs12", "pkcs7", "pkcs8",
	"pkey", "pkeyparam", "pkeyutl", "prime", "rand", "rehash", "req", "rsa",
	"rsautl", "s_client", "s_server", "s_time", "sess_id", "smime", "speed",
	"spkac", "srp", "storeutl", "ts", "verify", "version", "x509",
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
	if tool.ID != "openssl" || tool.Name != "openssl" {
		t.Fatalf("unexpected tool metadata: %+v", tool)
	}
	if tool.Version != "3.0.13" {
		t.Errorf("version = %q, want 3.0.13", tool.Version)
	}
	if tool.SourceKind != "help" {
		t.Errorf("source kind = %q, want help", tool.SourceKind)
	}
	if tool.SourceRef == "" || tool.AdapterVersion != "1" || tool.Summary == "" {
		t.Fatalf("incomplete tool metadata: %+v", tool)
	}
	if len(res.Entries) != 54 {
		t.Fatalf("entry count = %d, want 54 (root plus 53 standard commands)", len(res.Entries))
	}

	ids := make(map[string]bool, len(res.Entries))
	paths := make(map[string]bool, len(res.Entries))
	totalFlags := 0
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
		if e.Tool != "openssl" {
			t.Errorf("entry %s tool = %q, want openssl", e.ID, e.Tool)
		}
		if e.Summary == "" || e.Explanation == "" || e.Intent == "" {
			t.Errorf("entry %s has empty summary, explanation, or intent", e.ID)
		}
		if e.SourceRef != "fixture:openssl" {
			t.Errorf("entry %s source ref = %q, want fixture:openssl", e.ID, e.SourceRef)
		}
		if len(e.Path) > 0 && (len(e.Usage) == 0 || e.Synopsis == "") {
			t.Errorf("entry %s has no usage or synopsis", e.ID)
		}
		assertASCII(t, e.ID+" summary", e.Summary)
		assertASCII(t, e.ID+" explanation", e.Explanation)
		assertASCII(t, e.ID+" intent", e.Intent)
		assertASCII(t, e.ID+" synopsis", e.Synopsis)
		for _, u := range e.Usage {
			assertASCII(t, e.ID+" usage", u)
		}
		totalFlags += len(e.Flags)
		for _, f := range e.Flags {
			if f.Name == "" || strings.HasPrefix(f.Name, "-") || strings.ContainsAny(f.Name, " \t\n") {
				t.Errorf("entry %s has invalid flag name %q", e.ID, f.Name)
			}
			if !f.SingleDash {
				t.Errorf("entry %s flag %s must use SingleDash", e.ID, f.Name)
			}
			if f.Short != "" {
				t.Errorf("entry %s flag %s has unexpected short alias %q", e.ID, f.Name, f.Short)
			}
			if f.Type != "bool" && f.Type != "string" && f.Type != "int" {
				t.Errorf("entry %s flag %s has unexpected type %q", e.ID, f.Name, f.Type)
			}
			if f.Description == "" {
				t.Errorf("entry %s flag %s has empty description", e.ID, f.Name)
			}
			assertASCII(t, e.ID+" flag "+f.Name, f.Description)
		}
		for _, a := range e.Args {
			assertASCII(t, e.ID+" arg "+a.Name, a.Name)
			assertASCII(t, e.ID+" arg description", a.Description)
		}
		for _, ex := range e.Examples {
			if !strings.HasPrefix(ex.Command, "openssl ") {
				t.Errorf("entry %s example %q does not start with openssl", e.ID, ex.Command)
			}
			assertASCII(t, e.ID+" example", ex.Command)
			assertASCII(t, e.ID+" example description", ex.Description)
		}
	}
	if totalFlags < 700 {
		t.Errorf("total flag count = %d, want at least 700", totalFlags)
	}

	root := findEntry(t, res, "openssl")
	if len(root.Path) != 0 {
		t.Errorf("root path = %v, want empty", root.Path)
	}
	if root.Summary != "Cryptographic toolkit and SSL/TLS command-line utility" {
		t.Errorf("root summary = %q", root.Summary)
	}
	if root.Explanation != root.Summary {
		t.Errorf("root explanation = %q, want summary %q", root.Explanation, root.Summary)
	}
	for _, want := range []string{"cryptography", "ssl", "tls", "certificate", "x509"} {
		if !containsWord(root.Intent, want) {
			t.Errorf("root intent %q missing %q", root.Intent, want)
		}
	}

	for _, cmd := range requiredCommands {
		e := findEntry(t, res, spellbook.NewID("openssl", cmd))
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

	x509 := findEntry(t, res, "openssl:x509")
	if x509.Summary != "Display, convert, and sign X.509 certificates" {
		t.Errorf("x509 summary = %q", x509.Summary)
	}
	if x509.Synopsis != "x509 [options]" || len(x509.Usage) != 1 {
		t.Errorf("x509 usage = %v synopsis = %q", x509.Usage, x509.Synopsis)
	}
	if len(x509.Flags) < 70 {
		t.Errorf("x509 flag count = %d, want at least 70", len(x509.Flags))
	}
	if f, ok := findFlag(x509, "in"); !ok || f.Type != "string" || !f.SingleDash ||
		f.Description != "Certificate input, or CSR input file with -req (default stdin)" {
		t.Errorf("x509 in flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(x509, "help"); !ok || f.Type != "bool" || f.Description != "Display this summary" {
		t.Errorf("x509 help flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(x509, "checkend"); !ok || f.Type != "int" || !strings.Contains(f.Description, "Check whether cert expires") {
		t.Errorf("x509 checkend flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(x509, "days"); !ok || f.Type != "int" {
		t.Errorf("x509 days flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(x509, "CAform"); !ok || f.Type != "string" {
		t.Errorf("x509 CAform flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(x509, "noout"); !ok || f.Type != "bool" {
		t.Errorf("x509 noout flag = %+v, ok=%v", f, ok)
	}
	if len(x509.Examples) != 1 || x509.Examples[0].Command != "openssl x509 -in cert.pem -noout -text" {
		t.Errorf("x509 examples = %+v", x509.Examples)
	}

	req := findEntry(t, res, "openssl:req")
	if req.Summary != "Generate certificate requests and certificates" {
		t.Errorf("req summary = %q", req.Summary)
	}
	if f, ok := findFlag(req, "new"); !ok || f.Type != "bool" {
		t.Errorf("req new flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(req, "key"); !ok || f.Type != "string" {
		t.Errorf("req key flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(req, "x509"); !ok || f.Type != "bool" {
		t.Errorf("req x509 flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(req, "days"); !ok || f.Type != "int" {
		t.Errorf("req days flag = %+v, ok=%v", f, ok)
	}
	if len(req.Examples) != 1 || req.Examples[0].Command != "openssl req -new -key key.pem -out req.pem" {
		t.Errorf("req examples = %+v", req.Examples)
	}

	genpkey := findEntry(t, res, "openssl:genpkey")
	if genpkey.Summary != "Generate a private key" {
		t.Errorf("genpkey summary = %q", genpkey.Summary)
	}
	if f, ok := findFlag(genpkey, "algorithm"); !ok || f.Type != "string" {
		t.Errorf("genpkey algorithm flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(genpkey, "pkeyopt"); !ok || f.Type != "string" {
		t.Errorf("genpkey pkeyopt flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(genpkey, "genparam"); !ok || f.Type != "bool" {
		t.Errorf("genpkey genparam flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(genpkey, "out"); !ok || f.Type != "string" {
		t.Errorf("genpkey out flag = %+v, ok=%v", f, ok)
	}
	if !strings.Contains(genpkey.Explanation, "Order of options may be important") {
		t.Errorf("genpkey explanation = %q", genpkey.Explanation)
	}
	if len(genpkey.Examples) != 1 || genpkey.Examples[0].Command != "openssl genpkey -algorithm RSA -out key.pem" {
		t.Errorf("genpkey examples = %+v", genpkey.Examples)
	}

	ca := findEntry(t, res, "openssl:ca")
	if ca.Synopsis != "ca [options] [certreq...]" {
		t.Errorf("ca synopsis = %q", ca.Synopsis)
	}
	if a, ok := findArg(ca, "certreq"); !ok || a.Required || !a.Variadic || !strings.Contains(a.Description, "Certificate requests to be signed") {
		t.Errorf("ca certreq arg = %+v, ok=%v", a, ok)
	}
	if f, ok := findFlag(ca, "gencrl"); !ok || f.Type != "bool" {
		t.Errorf("ca gencrl flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(ca, "days"); !ok || f.Type != "int" {
		t.Errorf("ca days flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(ca, "in"); !ok || f.Type != "string" {
		t.Errorf("ca in flag = %+v, ok=%v", f, ok)
	}
	if len(ca.Examples) != 1 || ca.Examples[0].Command != "openssl ca -in req.pem -out newcert.pem" {
		t.Errorf("ca examples = %+v", ca.Examples)
	}

	cms := findEntry(t, res, "openssl:cms")
	if f, ok := findFlag(cms, "help"); !ok || f.Type != "bool" || f.Description != "Display this summary" {
		t.Errorf("cms help flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(cms, "cert"); !ok || f.Type != "string" || !f.Repeatable || !strings.Contains(f.Description, "Recipient certs") {
		t.Errorf("cms cert flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(cms, "encrypt"); !ok || f.Type != "bool" {
		t.Errorf("cms encrypt flag = %+v, ok=%v", f, ok)
	}

	sclient := findEntry(t, res, "openssl:s_client")
	if sclient.Synopsis != "s_client [options] [host:port]" {
		t.Errorf("s_client synopsis = %q", sclient.Synopsis)
	}
	if a, ok := findArg(sclient, "host:port"); !ok || a.Required || !strings.Contains(a.Description, "Where to connect") {
		t.Errorf("s_client host:port arg = %+v, ok=%v", a, ok)
	}
	if f, ok := findFlag(sclient, "connect"); !ok || f.Type != "string" || !strings.Contains(f.Description, "where to connect") {
		t.Errorf("s_client connect flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(sclient, "servername"); !ok || f.Type != "string" {
		t.Errorf("s_client servername flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(sclient, "tls1_2"); !ok || f.Type != "bool" {
		t.Errorf("s_client tls1_2 flag = %+v, ok=%v", f, ok)
	}

	version := findEntry(t, res, "openssl:version")
	if version.Synopsis != "version [options]" {
		t.Errorf("version synopsis = %q", version.Synopsis)
	}
	if f, ok := findFlag(version, "a"); !ok || f.Type != "bool" || !f.SingleDash {
		t.Errorf("version a flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(version, "v"); !ok || f.Type != "bool" {
		t.Errorf("version v flag = %+v, ok=%v", f, ok)
	}

	ciphers := findEntry(t, res, "openssl:ciphers")
	if a, ok := findArg(ciphers, "cipher"); !ok || a.Required || !strings.Contains(a.Description, "Cipher string to decode") {
		t.Errorf("ciphers cipher arg = %+v, ok=%v", a, ok)
	}
	if f, ok := findFlag(ciphers, "convert"); !ok || f.Type != "string" {
		t.Errorf("ciphers convert flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(ciphers, "V"); !ok || f.Type != "bool" {
		t.Errorf("ciphers V flag = %+v, ok=%v", f, ok)
	}

	enc := findEntry(t, res, "openssl:enc")
	if f, ok := findFlag(enc, "*"); !ok || f.Type != "bool" || f.Description != "Any supported cipher" {
		t.Errorf("enc wildcard flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(enc, "pbkdf2"); !ok || f.Type != "bool" {
		t.Errorf("enc pbkdf2 flag = %+v, ok=%v", f, ok)
	}
	if f, ok := findFlag(enc, "iter"); !ok || f.Type != "int" {
		t.Errorf("enc iter flag = %+v, ok=%v", f, ok)
	}

	rehash := findEntry(t, res, "openssl:rehash")
	if f, ok := findFlag(rehash, "h"); !ok || f.Type != "bool" {
		t.Errorf("rehash h flag = %+v, ok=%v", f, ok)
	}
	if a, ok := findArg(rehash, "directory"); !ok || a.Required || !a.Variadic || !strings.Contains(a.Description, "One or more directories") {
		t.Errorf("rehash directory arg = %+v, ok=%v", a, ok)
	}

	rsautl := findEntry(t, res, "openssl:rsautl")
	if !strings.Contains(rsautl.Explanation, "deprecated") {
		t.Errorf("rsautl explanation = %q", rsautl.Explanation)
	}
	if f, ok := findFlag(rsautl, "help"); !ok || f.Type != "bool" {
		t.Errorf("rsautl help flag = %+v, ok=%v", f, ok)
	}

	errstr := findEntry(t, res, "openssl:errstr")
	if a, ok := findArg(errstr, "errnum"); !ok || !a.Required || !a.Variadic || a.Description != "Error number(s) to decode" {
		t.Errorf("errstr errnum arg = %+v, ok=%v", a, ok)
	}

	helpEntry := findEntry(t, res, "openssl:help")
	if helpEntry.Synopsis != "help [options] [command]" {
		t.Errorf("help synopsis = %q", helpEntry.Synopsis)
	}
	if a, ok := findArg(helpEntry, "command"); !ok || a.Required {
		t.Errorf("help command arg = %+v, ok=%v", a, ok)
	}
	if f, ok := findFlag(helpEntry, "help"); !ok || f.Type != "bool" {
		t.Errorf("help help flag = %+v, ok=%v", f, ok)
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

func TestMissingFixtures(t *testing.T) {
	if _, err := New().Index(context.Background(), t.TempDir()); err == nil {
		t.Fatal("Index on an empty fixture directory must fail")
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "openssl" {
		t.Errorf("ID() = %q, want openssl", got)
	}
}
