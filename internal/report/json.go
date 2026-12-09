package report

import (
	"encoding/json"
	"io"
)

// jsonDocument is the JSON of a document report: the version first, then the
// fields of the Document.
type jsonDocument struct {
	Version int `json:"report_version"`
	Document
}

func renderJSON(w io.Writer, d Document) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(jsonDocument{Version: Version, Document: d})
}
