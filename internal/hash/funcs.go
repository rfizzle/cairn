package hash

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// excludedItemKeys are the contract item keys that do not change what an item
// checks, so editing them invalidates nothing. applies_when decides only
// whether a criterion is asked, never what its verdict answers.
//
// See docs/architecture.md#1-file-formats and
// docs/decisions.md#d14-how-is-a-criterion-not-applicable.
var excludedItemKeys = []string{"message", "fix", "level", "description", "applies_when"}

// NormSection is one counted section of a document, heading and body both
// already normalised by the caller (markdown.Normalize). hash imports nothing
// from the module, so it cannot normalise for itself.
type NormSection struct {
	Heading string
	Body    string
}

func sum(prefix string, parts ...string) string {
	h := sha256.New()
	h.Write([]byte(prefix))
	for _, p := range parts {
		h.Write([]byte(p))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// Content hashes a file's bytes after a UTF-8 BOM is removed, CRLF is changed
// to LF and one trailing LF is guaranteed. Nothing else is changed.
func Content(b []byte) string {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if !bytes.HasSuffix(b, []byte("\n")) {
		b = append(b[:len(b):len(b)], '\n')
	}
	return sum(PrefixContent, string(b))
}

// Norm hashes the counted sections in the order given: for each, "## ", the
// heading, a newline, the body and a newline.
func Norm(sections []NormSection) string {
	var sb strings.Builder
	for _, s := range sections {
		sb.WriteString("## ")
		sb.WriteString(s.Heading)
		sb.WriteString("\n")
		sb.WriteString(s.Body)
		sb.WriteString("\n")
	}
	return sum(PrefixNorm, sb.String())
}

// Item hashes a contract item's fields as canonical JSON, leaving out message,
// fix, level, description and applies_when. The caller's map is not changed.
func Item(fields map[string]any) string {
	kept := make(map[string]any, len(fields))
	for k, v := range fields {
		kept[k] = v
	}
	for _, k := range excludedItemKeys {
		delete(kept, k)
	}
	return sum(PrefixItem, Canonical(kept))
}

// Fingerprint hashes a finding's identity: the document path, the rule id, the
// section id or heading (empty when there is none) and the normalised matched
// text, separated by NUL. No line number goes in, so moving text does not
// change it.
func Fingerprint(doc, rule, section, text string) string {
	return sum(PrefixFingerprint, doc, "\x00", rule, "\x00", section, "\x00", text)
}

// Prompt hashes a grading prompt template: the template text alone, never a
// prompt rendered from it, so the hash names the instructions and not the
// document or the criterion they were filled with.
func Prompt(template string) string {
	return sum(PrefixPrompt, template)
}

// Canonical is the JSON every hashed or stored map is written in: encoding/json
// Marshal, so map keys are sorted, with no indentation. It panics on a value
// JSON cannot hold; callers pass decoded TOML or JSON.
func Canonical(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic("hash: canonical JSON: " + err.Error())
	}
	return string(b)
}
