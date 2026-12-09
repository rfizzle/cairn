package cli

import (
	"bytes"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func testEnv() (Env, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return Env{
		Stdout: &out,
		Stderr: &errOut,
		Now:    func() time.Time { return time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC) },
		Getenv: func(string) string { return "" },
	}, &out, &errOut
}

func TestVersionPrintsHashVersion(t *testing.T) {
	env, out, _ := testEnv()
	if code := Run([]string{"version"}, env); code != ExitOK {
		t.Fatalf("exit code = %d, want %d", code, ExitOK)
	}
	got := out.String()
	if !strings.HasPrefix(got, "cairn ") || !strings.Contains(got, "hash_version 1") {
		t.Errorf("version line = %q, want it to start with \"cairn \" and contain \"hash_version 1\"", got)
	}
	if strings.Count(got, "\n") != 1 {
		t.Errorf("version output = %q, want exactly one line", got)
	}
}

func TestVersionRefusesArguments(t *testing.T) {
	env, _, errOut := testEnv()
	if code := Run([]string{"version", "extra"}, env); code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if errOut.Len() == 0 {
		t.Error("expected a message on stderr")
	}
}

func TestWriteVersionFromBuildInfo(t *testing.T) {
	tests := []struct {
		name string
		info debug.BuildInfo
		want string
	}{
		{
			name: "tree build",
			info: debug.BuildInfo{GoVersion: "go1.27.1", Main: debug.Module{Version: "(devel)"}},
			want: "cairn (devel) revision unknown modified false go1.27.1 hash_version 1\n",
		},
		{
			name: "tagged install",
			info: debug.BuildInfo{
				GoVersion: "go1.27.1",
				Main:      debug.Module{Version: "v0.1.0"},
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: "abc123"},
					{Key: "vcs.modified", Value: "true"},
				},
			},
			want: "cairn v0.1.0 revision abc123 modified true go1.27.1 hash_version 1\n",
		},
		{
			name: "no build information",
			info: debug.BuildInfo{},
			want: "cairn (devel) revision unknown modified false unknown hash_version 1\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			writeVersion(&out, &tt.info)
			if out.String() != tt.want {
				t.Errorf("got %q, want %q", out.String(), tt.want)
			}
		})
	}
}

func TestUnknownCommandExitsTwo(t *testing.T) {
	env, out, errOut := testEnv()
	if code := Run([]string{"frobnicate"}, env); code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty", out.String())
	}
	if !strings.Contains(errOut.String(), `unknown command "frobnicate"`) {
		t.Errorf("stderr = %q, want it to name the command", errOut.String())
	}
}

func TestNoArgumentsExitsTwoWithUsage(t *testing.T) {
	env, _, errOut := testEnv()
	if code := Run(nil, env); code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(errOut.String(), "usage: cairn") {
		t.Errorf("stderr = %q, want usage", errOut.String())
	}
}

func TestHelpExitsZero(t *testing.T) {
	env, out, _ := testEnv()
	if code := Run([]string{"help"}, env); code != ExitOK {
		t.Fatalf("exit code = %d, want %d", code, ExitOK)
	}
	if !strings.Contains(out.String(), "version") {
		t.Errorf("stdout = %q, want the command list", out.String())
	}
}
