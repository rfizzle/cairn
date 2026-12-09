// Package state reads and writes the per-document state files and follows a
// document that moved.
//
// A state file is JSON at .cairn/docs/<path>.json under the corpus root, one
// per attested or pinned document, mirroring the document tree. Save is the
// only writer: keys are sorted at every level, each leaf record (an
// attestation, a pin, a verdict, an override, a history event) is one compact
// line, and the file replaces the old one by rename, so two branches that
// touch different records change different lines and a crash leaves the old
// file whole. Parse refuses an unknown key, naming its line.
//
// The package takes bytes and a root directory and imports only hash and keys
// from this module. Follow works on plain data (the renames git reported and the content
// hashes of the documents that have no state), so the caller asks git and
// reads the documents.
//
// See docs/architecture.md#3-document-identity-and-dependency-pinning and
// docs/architecture.md#5-bars-attestation-and-the-ratchet.
package state
