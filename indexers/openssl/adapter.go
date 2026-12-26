// Package openssl implements the spellbook adapter for the OpenSSL command
// line tool. Fixtures hold sanitized output from "openssl help" and
// "openssl <command> -help" for every standard command. Index parses those
// committed fixtures offline and deterministically, producing a root entry
// plus one entry per standard command.
package openssl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// Stable identifiers and defaults for generated OpenSSL spellbook data.
const (
	toolID         = "openssl"
	toolName       = "openssl"
	toolSummary    = "Cryptographic toolkit and SSL/TLS command-line utility"
	sourceKind     = "help"
	sourceRef      = "OpenSSL 3.0.13 30 Jan 2024 (Ubuntu 24.04) help and command -help output"
	adapterVersion = "1"
	maxExplanation = 2000
	entrySourceRef = "fixture:openssl"
	rootIntent     = "cryptography crypto ssl tls certificate x509 key encrypt decrypt hash sign verify digest rsa ec"
)

// Adapter implements spellbook.Adapter for OpenSSL.
type Adapter struct{}

// New returns the OpenSSL spellbook adapter.
func New() spellbook.Adapter { return &Adapter{} }

// ID returns the stable tool identifier.
func (a *Adapter) ID() string { return toolID }

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// Index parses the committed fixtures and returns the OpenSSL spellbook
// result. It reads only fixtureDir, never executes openssl, and never accesses
// the network.
func (a *Adapter) Index(ctx context.Context, fixtureDir string) (spellbook.Result, error) {
	if err := ctx.Err(); err != nil {
		return spellbook.Result{}, err
	}
	meta, texts, err := helpadapter.LoadFixtures(fixtureDir, toolID, toolName, sourceKind, sourceRef, adapterVersion)
	if err != nil {
		return spellbook.Result{}, err
	}
	rootRaw, ok := texts[""]
	if !ok || strings.TrimSpace(rootRaw) == "" {
		return spellbook.Result{}, errors.New("openssl: help.json is missing the root help text")
	}
	examples, err := loadExamples(fixtureDir)
	if err != nil {
		return spellbook.Result{}, err
	}

	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	root := spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: summary,
		SourceRef:   entrySourceRef,
	}
	root.Normalize()
	if err := root.Validate(); err != nil {
		return spellbook.Result{}, fmt.Errorf("openssl root: %w", err)
	}

	keys := helpadapter.SortedKeys(texts)
	entries := make([]spellbook.Entry, 0, len(keys))
	entries = append(entries, root)
	seen := map[string]bool{root.ID: true}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return spellbook.Result{}, err
		}
		path := helpadapter.SplitPathKey(key)
		if len(path) == 0 {
			continue
		}
		cmd := path[len(path)-1]
		parsed := parseCommandHelp(cmd, helpadapter.SanitizeHelp(texts[key]))
		entry := buildEntry(key, path, parsed, examples[key])
		if seen[entry.ID] {
			return spellbook.Result{}, fmt.Errorf("openssl: duplicate entry id %q", entry.ID)
		}
		seen[entry.ID] = true
		entries = append(entries, entry)
	}

	return spellbook.Result{Tool: meta.ToolInfo(), Entries: entries}, nil
}

// buildEntry assembles, normalizes, and validates one command entry.
func buildEntry(key string, path []string, parsed parsedHelp, examples []spellbook.Example) spellbook.Entry {
	cmd := path[len(path)-1]
	summary := commandSummaries[cmd]
	if summary == "" {
		summary = helpadapter.HumanizePath(path, toolName)
	}
	explanation := summary
	if prose := collapseSpaces(strings.Join(parsed.Prose, " ")); prose != "" {
		explanation = summary + " " + prose
	}
	explanation = truncateText(explanation, maxExplanation)
	entry := spellbook.Entry{
		ID:          spellbook.NewID(toolID, path...),
		Tool:        toolID,
		Path:        path,
		Summary:     summary,
		Intent:      intentFor(key, cmd),
		Explanation: explanation,
		Synopsis:    parsed.Synopsis,
		Usage:       parsed.Usage,
		Args:        parsed.Args,
		Flags:       parsed.Flags,
		Examples:    cleanExamples(examples),
		SourceRef:   entrySourceRef,
	}
	entry.Normalize()
	return entry
}

// cleanExamples trims example fields and drops entries without a command.
func cleanExamples(examples []spellbook.Example) []spellbook.Example {
	if len(examples) == 0 {
		return nil
	}
	out := make([]spellbook.Example, 0, len(examples))
	for _, ex := range examples {
		ex.Command = strings.TrimSpace(ex.Command)
		ex.Description = collapseSpaces(ex.Description)
		if ex.Command != "" {
			out = append(out, ex)
		}
	}
	return out
}

// loadExamples reads optional fixtures/examples.json. Missing files are
// allowed so help-only fixture sets remain valid.
func loadExamples(fixtureDir string) (map[string][]spellbook.Example, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "examples.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read examples.json: %w", err)
	}
	var parsed examplesFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse examples.json: %w", err)
	}
	return parsed.Examples, nil
}

// commandSummaries holds concise descriptions keyed by standard command. They
// follow the command descriptions in the OpenSSL 3.0.13 manual pages.
var commandSummaries = map[string]string{
	"asn1parse":   "Parse an ASN.1 sequence",
	"ca":          "Sign certificate requests and manage a certificate authority",
	"ciphers":     "List or convert SSL/TLS cipher suites",
	"cmp":         "Certificate Management Protocol (CMP) client and server",
	"cms":         "Cryptographic Message Syntax (CMS) command",
	"crl":         "Certificate revocation list (CRL) utility",
	"crl2pkcs7":   "Create a PKCS#7 structure from a CRL and certificates",
	"dgst":        "Compute and sign message digests",
	"dhparam":     "Generate and manipulate Diffie-Hellman parameters",
	"dsa":         "Process DSA keys",
	"dsaparam":    "Generate and manipulate DSA parameters",
	"ec":          "Process EC keys",
	"ecparam":     "Generate and manipulate EC parameters",
	"enc":         "Encrypt or decrypt with symmetric ciphers",
	"engine":      "Load and query cryptographic engines",
	"errstr":      "Look up OpenSSL error codes",
	"fipsinstall": "Install and verify the FIPS provider configuration",
	"gendsa":      "Generate a DSA private key from parameters",
	"genpkey":     "Generate a private key",
	"genrsa":      "Generate an RSA private key",
	"help":        "Display command help",
	"info":        "Print OpenSSL builtin information",
	"kdf":         "Perform key derivation function operations",
	"list":        "List algorithms and features",
	"mac":         "Perform message authentication code operations",
	"nseq":        "Create or examine a Netscape certificate sequence",
	"ocsp":        "Online Certificate Status Protocol (OCSP) utility",
	"passwd":      "Compute password hashes",
	"pkcs12":      "Parse and create PKCS#12 files",
	"pkcs7":       "Parse and create PKCS#7 structures",
	"pkcs8":       "Convert private keys to and from PKCS#8 format",
	"pkey":        "Process public and private keys",
	"pkeyparam":   "Process public key algorithm parameters",
	"pkeyutl":     "Perform public key algorithm operations",
	"prime":       "Test and generate prime numbers",
	"rand":        "Generate pseudorandom bytes",
	"rehash":      "Create hash symlinks for certificate files",
	"req":         "Generate certificate requests and certificates",
	"rsa":         "Process RSA keys",
	"rsautl":      "RSA utility (deprecated)",
	"s_client":    "SSL/TLS client program",
	"s_server":    "SSL/TLS server program",
	"s_time":      "SSL/TLS performance timing program",
	"sess_id":     "Process SSL/TLS session data",
	"smime":       "S/MIME message utility",
	"speed":       "Benchmark OpenSSL cryptographic algorithms",
	"spkac":       "Generate and print SPKAC data",
	"srp":         "Maintain an SRP password file",
	"storeutl":    "Retrieve objects from a store URI",
	"ts":          "Time Stamping Authority command",
	"verify":      "Verify X.509 certificate chains",
	"version":     "Print OpenSSL version information",
	"x509":        "Display, convert, and sign X.509 certificates",
}

// intentSynonyms maps standard commands to deterministic search keywords.
var intentSynonyms = map[string]string{
	"asn1parse":   "parse asn1 der certificate structure decode",
	"ca":          "certificate authority sign issue revoke crl",
	"ciphers":     "list cipher suites ssl tls",
	"cmp":         "certificate management protocol enrollment",
	"cms":         "cryptographic message syntax sign encrypt decrypt",
	"crl":         "certificate revocation list verify",
	"crl2pkcs7":   "crl pkcs7 bundle convert",
	"dgst":        "digest hash checksum sign verify sha256 md5",
	"dhparam":     "diffie hellman dh parameters generate",
	"dsa":         "dsa key process",
	"dsaparam":    "dsa parameters generate",
	"ec":          "elliptic curve key process",
	"ecparam":     "elliptic curve parameters generate",
	"enc":         "encrypt decrypt symmetric cipher base64",
	"engine":      "hardware engine load query",
	"errstr":      "error string decode lookup",
	"fipsinstall": "fips module config install",
	"gendsa":      "generate dsa key parameters",
	"genpkey":     "generate private key",
	"genrsa":      "generate rsa key",
	"help":        "usage commands documentation",
	"info":        "build configuration directories",
	"kdf":         "key derivation function",
	"list":        "algorithms ciphers digests providers features",
	"mac":         "message authentication code",
	"nseq":        "netscape certificate sequence",
	"ocsp":        "online certificate status revocation",
	"passwd":      "password hash crypt",
	"pkcs12":      "pfx export import bundle",
	"pkcs7":       "pkcs7 cms convert",
	"pkcs8":       "private key convert",
	"pkey":        "public private key process",
	"pkeyparam":   "public key parameters",
	"pkeyutl":     "public key operations encrypt decrypt sign verify",
	"prime":       "prime numbers test generate",
	"rand":        "random bytes generate",
	"rehash":      "hash symlinks c_rehash certificates",
	"req":         "certificate request csr generate",
	"rsa":         "rsa key process",
	"rsautl":      "deprecated rsa encryption sign",
	"s_client":    "tls client connect debug",
	"s_server":    "tls server listen debug",
	"s_time":      "tls benchmark timing performance",
	"sess_id":     "session inspect ssl",
	"smime":       "s mime sign encrypt decrypt",
	"speed":       "benchmark performance speed",
	"spkac":       "generate print spkac",
	"srp":         "srp password file",
	"storeutl":    "store uri utility",
	"ts":          "timestamp authority time stamp",
	"verify":      "verify certificate chain",
	"version":     "version build info",
	"x509":        "certificate display sign convert",
}

// intentFor builds the deterministic intent keyword string for a command.
func intentFor(key, cmd string) string {
	words := make([]string, 0, 8)
	seen := make(map[string]bool)
	add := func(w string) {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" || seen[w] {
			return
		}
		seen[w] = true
		words = append(words, w)
	}
	add(cmd)
	for _, w := range strings.Fields(intentSynonyms[cmd]) {
		add(w)
	}
	if key != cmd {
		for _, w := range strings.Fields(key) {
			add(w)
		}
	}
	if len(words) == 0 {
		return cmd
	}
	return strings.Join(words, " ")
}
