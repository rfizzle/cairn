package cli

import (
	"fmt"
	"io"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/rfizzle/cairn/internal/model"
)

// binaryVersion is the version the toolchain stamped into the binary: the tag
// for `go install …@tag`, "(devel)" for a tree build. A test replaces it.
var binaryVersion = func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}

// pseudoVersion matches the end of a Go module pseudo-version: a UTC
// timestamp and a twelve-character commit hash.
var pseudoVersion = regexp.MustCompile(`\d{14}-[0-9a-f]{12}(\+[0-9A-Za-z.]+)?$`)

// checkMinVersion enforces [cairn] min_version: a binary older than the model
// asks for refuses to run, naming both versions, so a stale CI image fails
// loudly instead of running old rules. A build with no release version, a
// tree build, passes with a warning.
func checkMinVersion(minVersion, have string, stderr io.Writer) error {
	if minVersion == "" {
		return nil
	}
	want, ok := parseVersion(minVersion)
	if !ok {
		return fmt.Errorf("%s: cairn.min_version: %q is not a version N.N.N", model.File, minVersion)
	}
	got, ok := parseVersion(have)
	// A pseudo-version, from `go install …@<branch or commit>`, names no
	// release, so it is treated as a tree build.
	if !ok || pseudoVersion.MatchString(have) {
		if have == "" {
			have = "(devel)"
		}
		fmt.Fprintf(stderr, "cairn: warning: %s asks for cairn %s or later; this is a %s build, which is not checked\n",
			model.File, minVersion, have)
		return nil
	}
	for i := range want {
		if got[i] != want[i] {
			if got[i] < want[i] {
				return fmt.Errorf("%s: cairn.min_version: this repository needs cairn %s or later; this binary is %s",
					model.File, minVersion, have)
			}
			return nil
		}
	}
	return nil
}

// parseVersion reads N.N.N with an optional leading v and ignores a
// pre-release or build suffix.
func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(s, "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
