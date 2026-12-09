// Package pack loads a pack file, .cairn/packs/<name>/pack.toml, into data the
// core interprets: the link syntax the scanner reads, resolvers that map a link
// target to a document, metadata sources that read fields from a document, and
// the header and rule items that join the contract merge. A pack never loads
// code; the exec rule is declared here and checked for shape, and the rule
// runner is what runs it.
//
// Load takes an fs.FS. Layer hands the items to contract.Load as a
// contract.PackLayer, so this package imports contract and not the other way
// round. Package packtest holds the suites every MetadataSource and Resolver
// passes. This package must not import corpus or rule.
//
// See docs/architecture.md#11-core-and-pack-boundary.
package pack
