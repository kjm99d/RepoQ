package api

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CodexRunner executes the local `codex` CLI in a sandboxed, read-only mode
// against a workspace directory. The model and reasoning effort come from
// AppConfig at boot time only — there is no per-request injection path — so
// the argv is fully under operator control.
type CodexRunner struct {
	cfg AppConfig
}

// NewCodexRunner returns a runner bound to cfg. cfg.CodexModel and
// cfg.CodexReasoningEffort are evaluated at runtime per call but are sourced
// from boot-time flags/env, never from request bodies.
func NewCodexRunner(cfg AppConfig) *CodexRunner {
	return &CodexRunner{cfg: cfg}
}

// Run executes codex against an ephemeral temp workspace.
func (cr *CodexRunner) Run(ctx context.Context, prompt string) (string, error) {
	return cr.RunInWorkspace(ctx, "", prompt)
}

// codexErrorMaxChars caps the upstream stderr we echo back into errors and
// logs. codex can emit filesystem paths and embedded prompts on failure;
// truncating limits accidental disclosure while preserving the first line(s).
const codexErrorMaxChars = 256

// validateCodexWorkDir refuses workspace paths that would let a caller escape
// the intended sandbox. The path must be absolute and free of `..` segments
// before exec.CommandContext is invoked. Workspace paths are constructed from
// repository metadata (project/repo names), so a malicious admin renaming a
// repository to include `../` would otherwise traverse out of the cache root.
func validateCodexWorkDir(p string) error {
	p = strings.TrimSpace(p)
	if p == "" {
		return fmt.Errorf("codex workspace is empty")
	}
	if strings.Contains(p, "..") {
		return fmt.Errorf("codex workspace path must not contain '..': %s", p)
	}
	if !filepath.IsAbs(p) {
		return fmt.Errorf("codex workspace path must be absolute: %s", p)
	}
	return nil
}

// RunInWorkspace executes codex with cmd.Dir pinned to workspaceDir. When
// workspaceDir is empty an ephemeral temp dir is used. The work dir is
// validated to be absolute and free of traversal sequences before the child
// process is spawned.
func (cr *CodexRunner) RunInWorkspace(ctx context.Context, workspaceDir, prompt string) (string, error) {
	tmpDir, err := os.MkdirTemp("", "qa-codex-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)
	workDir := strings.TrimSpace(workspaceDir)
	if workDir == "" {
		workDir = tmpDir
	}
	absWorkDir, err := filepath.Abs(workDir)
	if err != nil {
		return "", err
	}
	workDir = absWorkDir
	if err := validateCodexWorkDir(workDir); err != nil {
		return "", err
	}
	if info, err := os.Stat(workDir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("codex workspace is not available: %s", workDir)
	}
	outFile := filepath.Join(tmpDir, "answer.txt")
	args := []string{
		"exec",
		"--json",
		"--ephemeral",
		"--skip-git-repo-check",
		"--sandbox", "read-only",
		"-C", workDir,
		"-o", outFile,
	}
	// CodexModel / CodexReasoningEffort are operator-controlled (boot env or
	// flag); no request-level data reaches argv here.
	if strings.TrimSpace(cr.cfg.CodexModel) != "" {
		args = append(args, "-m", cr.cfg.CodexModel)
	}
	if effort := strings.TrimSpace(cr.cfg.CodexReasoningEffort); effort != "" {
		args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", effort))
	}
	args = append(args, "-")
	model := firstNonEmpty(cr.cfg.CodexModel, "(default)")
	effort := firstNonEmpty(cr.cfg.CodexReasoningEffort, "(default)")
	logger := LoggerFromContext(ctx)
	logger.Info("codex_exec_start",
		"model", model,
		"reasoning", effort,
		"workspace", workDir,
		"prompt_chars", len(prompt),
	)

	cmd := exec.CommandContext(ctx, "codex", args...)
	cmd.Dir = workDir
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Env = filteredCodexEnv()

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		msg = truncate(msg, codexErrorMaxChars)
		logger.Warn("codex_exec_failed",
			"model", model,
			"reasoning", effort,
			"workspace", workDir,
			"error", msg,
		)
		return "", fmt.Errorf("codex exec failed: %s: %w", msg, err)
	}

	data, err := os.ReadFile(outFile)
	if err != nil {
		return "", fmt.Errorf("read codex output: %w", err)
	}
	answer := strings.TrimSpace(string(data))
	if answer == "" {
		return "", fmt.Errorf("codex returned an empty answer")
	}
	logger.Info("codex_exec_completed",
		"model", model,
		"reasoning", effort,
		"workspace", workDir,
		"answer_chars", len(answer),
	)
	return answer, nil
}

// truncate clips s to at most n runes, appending an ellipsis when shortened.
// Used to keep upstream error blobs (codex stderr, git output) bounded in
// logs and user-facing errors.
func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

func filteredCodexEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	allowAPIKey := os.Getenv("CODEX_ALLOW_OPENAI_API_KEY") == "1"
	for _, e := range env {
		switch {
		case strings.HasPrefix(e, "AZDO_PAT="):
			continue
		case strings.HasPrefix(e, "AZURE_DEVOPS_EXT_PAT="):
			continue
		case strings.HasPrefix(e, "OPENAI_API_KEY=") && !allowAPIKey:
			continue
		default:
			out = append(out, e)
		}
	}
	return out
}
