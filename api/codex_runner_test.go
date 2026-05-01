package api

import (
	"runtime"
	"strings"
	"testing"
)

func TestValidateCodexWorkDirRejectsTraversal(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr string
	}{
		{name: "empty", in: "", wantErr: "empty"},
		{name: "whitespace", in: "   ", wantErr: "empty"},
		{name: "relative", in: "subdir", wantErr: "absolute"},
		{name: "relative dot", in: "./subdir", wantErr: "absolute"},
		{name: "parent traversal", in: "/tmp/../etc", wantErr: "must not contain '..'"},
		{name: "embedded traversal", in: "/var/qa/..secret", wantErr: "must not contain '..'"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCodexWorkDir(tc.in)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestValidateCodexWorkDirAcceptsAbsolute(t *testing.T) {
	good := "/var/qa/workspace"
	if runtime.GOOS == "windows" {
		good = `C:\qa\workspace`
	}
	if err := validateCodexWorkDir(good); err != nil {
		t.Fatalf("validateCodexWorkDir(%q) = %v, want nil", good, err)
	}
}

func TestSafePathPartStripsTraversal(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "", want: "unknown"},
		{in: "..", want: "unknown"},
		{in: "../etc", want: "_etc"},
		{in: "good", want: "good"},
		{in: "with/slash", want: "with_slash"},
		{in: "..weird..", want: "weird"},
		{in: "in..side", want: "in_side"},
	}
	for _, tc := range cases {
		got := safePathPart(tc.in)
		if got != tc.want {
			t.Errorf("safePathPart(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("hello world", 5); got != "hello..." {
		t.Fatalf("truncate basic = %q", got)
	}
	if got := truncate("short", 100); got != "short" {
		t.Fatalf("truncate noop = %q", got)
	}
	if got := truncate("anything", 0); got != "" {
		t.Fatalf("truncate zero = %q", got)
	}
}
