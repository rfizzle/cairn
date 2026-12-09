package model

import "strings"

// IsRetired reports whether a document with these metadata fields is retired:
// the field named by [lifecycle] retired holds one of its values, compared
// without regard to case or surrounding space. With no retired field it is
// false.
//
// See docs/architecture.md#6-one-lifecycle-fact-retired.
func (l Lifecycle) IsRetired(metadata map[string]string) bool {
	if l.RetiredField == "" {
		return false
	}
	got, ok := metadata[l.RetiredField]
	if !ok {
		return false
	}
	got = strings.TrimSpace(got)
	for _, v := range l.RetiredValues {
		if strings.EqualFold(got, strings.TrimSpace(v)) {
			return true
		}
	}
	return false
}
