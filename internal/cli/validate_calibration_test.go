package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/calibration"
)

// validate checks a calibration file: unknown keys and bad values with file
// and line, an example for a criterion the type lacks, a file for no type,
// and a path that does not exist as a warning.
func TestValidateChecksCalibrationFiles(t *testing.T) {
	root := handbook(t, true)
	bad := `[calibration]
type = "standard"
colour = "blue"

[[example]]
criterion = "no-such-criterion"
text      = "A passage."
expect    = "pass"
by        = "Platform Team"

[[example]]
criterion    = "reusable"
path         = "Standards/Gone.md"
content_hash = "sha256:` + strings.Repeat("0", 64) + `"
expect       = "pass"
by           = "Platform Team"
`
	if err := write(root, calibration.File("standard"), bad); err != nil {
		t.Fatal(err)
	}
	if err := write(root, calibration.File("memo"), "[calibration]\ntype = \"memo\"\n"); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, root, "validate")
	if code != ExitUsage {
		t.Errorf("exit %d", code)
	}
	golden(t, "calibrate/validate.txt", []byte(out))

	if err := write(root, calibration.File("standard"), strings.Replace(strings.Replace(bad, "colour = \"blue\"\n", "", 1), `expect    = "pass"`, `expect    = "maybe"`, 1)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(calibration.File("memo")))); err != nil {
		t.Fatal(err)
	}
	_, out, _ = run(t, root, "validate")
	if !strings.Contains(out, `.cairn/calibration/standard.toml:7: example.expect: "maybe" is not pass or fail`) {
		t.Errorf("a bad expect is not named:\n%s", out)
	}
}
