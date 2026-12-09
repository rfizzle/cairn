package cli

import (
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/model"
)

// Every example on the generated model page is a file validate accepts.
func TestModelReferenceExamplesValidate(t *testing.T) {
	for _, e := range model.Reference.Examples {
		t.Run(e.Title, func(t *testing.T) {
			fsys := fstest.MapFS{model.File: {Data: []byte(e.Body)}}
			v := validateTree(fsys, t.TempDir())
			for _, p := range v.Problems {
				if p.Severity == severityError {
					t.Errorf("%s", p.text())
				}
			}
			if len(v.Skipped) > 0 {
				t.Errorf("stages skipped: %v", v.Skipped)
			}
		})
	}
}
