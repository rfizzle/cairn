// Package corpus works out which files are documents and what each one is.
//
// Discover lists the documents under a root: tracked files that match the
// model's include globs and no exclude glob, never under a dot-directory and
// never ignored by git; untracked files only when asked for or named. A
// Loader reads one document: its text, its scan with the packs' link syntax,
// its metadata from the packs' sources, and its type, which Resolve works out
// from the model's match tables. NewIndex holds the loaded documents, answers
// lookups by path, H1 and metadata field (it is the pack.Index the resolvers
// read), and resolves every link. Document.Edges turns the resolved links into
// derives and related edges by section; Index.CitedBy answers the reverse
// question, who cites a document, and Index.Impact walks it to a depth. Open
// runs all of it.
//
// Paths are slash-separated and relative to the root. The package reads
// documents and never writes them. It must not import rule, state, bar or
// drift: what a document is cannot depend on what was attested.
//
// See docs/architecture.md#corpus-model-cairncairntoml,
// docs/architecture.md#2-type-resolution and
// docs/architecture.md#dependency-edges.
package corpus
