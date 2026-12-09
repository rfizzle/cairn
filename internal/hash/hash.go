// Package hash holds the one version number every stored hash depends on and
// the domain prefix of each kind of hash.
//
// Every hash Cairn stores is "sha256:" and 64 lowercase hex characters of a
// SHA-256 over a domain prefix line followed by the input, so a hash from one
// domain can never equal a hash from another. The constant and every prefix
// live here and nowhere else. Changing what goes into a hash changes
// HashVersion, and state files written at another version are read, never
// silently reinterpreted.
//
// The functions that compute the hashes are in funcs.go; this package imports
// nothing else from the module.
package hash

// HashVersion is written to every state file as "hash_version".
const HashVersion = 1

// Domain prefixes. Each is hashed ahead of its input, newline included.
const (
	PrefixContent     = "cairn-content/1\n"
	PrefixNorm        = "cairn-norm/1\n"
	PrefixItem        = "cairn-item/1\n"
	PrefixFingerprint = "cairn-fp/1\n"
	PrefixPrompt      = "cairn-prompt/1\n"
)
