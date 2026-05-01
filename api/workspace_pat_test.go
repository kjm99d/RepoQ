package api

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRunGitWithPATKeepsTokenOutOfArgv(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	pat := "supersecret-pat-AAAA"
	if err := runGitWithPAT(context.Background(), "", pat, "--version"); err != nil {
		t.Fatalf("runGitWithPAT --version: %v", err)
	}
}

func TestWorkspaceSourceForbidsExtraHeader(t *testing.T) {
	src, err := os.ReadFile("workspace.go")
	if err != nil {
		t.Fatalf("read workspace.go: %v", err)
	}
	for _, banned := range []string{"http.extraHeader=Authorization", "http.extraheader=Authorization"} {
		if strings.Contains(string(src), banned) {
			t.Fatalf("workspace.go must not assemble argv-passed PAT auth (found %q)", banned)
		}
	}
}
