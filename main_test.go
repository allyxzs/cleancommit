package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictArguments(t *testing.T) {
	for _, args := range [][]string{
		{"check", "argumento-typo"},
		{"suggest", "--plain", "--commit"},
		{"suggest", "--working", "--commit"},
		{"check", "--working", "--range", "HEAD~1..HEAD"},
		{"version", "extra"},
		{"rules", "extra"},
		{"init", "extra"},
		{"hook", "install", "extra"},
	} {
		if code := run(args); code != 2 {
			t.Errorf("run(%v) = %d, esperado 2", args, code)
		}
	}
	if code := run([]string{"version"}); code != 0 {
		t.Errorf("version = %d, esperado 0", code)
	}
}

func captureStdout(t *testing.T, fn func() int) (string, int) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := fn()
	w.Close()
	os.Stdout = old
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func TestRulesJSON(t *testing.T) {
	out, code := captureStdout(t, func() int { return run([]string{"rules", "--json"}) })
	if code != 0 || !strings.Contains(out, `"id": "js-debugger"`) || !strings.Contains(out, `"severity": "error"`) {
		t.Errorf("rules --json inesperado (code=%d): %.200s", code, out)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Teste", "GIT_AUTHOR_EMAIL=teste@example.com",
		"GIT_COMMITTER_NAME=Teste", "GIT_COMMITTER_EMAIL=teste@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestCheckWorkingAndSuggestCommitGuard(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.email", "teste@example.com")
	gitIn(t, dir, "config", "user.name", "Teste")
	gitIn(t, dir, "config", "core.hooksPath", filepath.Join(dir, ".git", "hooks"))
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("const a = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "base")

	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWd)

	// Arquivo novo não rastreado com debugger: --working tem que bloquear.
	if err := os.WriteFile(filepath.Join(dir, "novo.js"), []byte("debugger;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := captureStdout(t, func() int { return run([]string{"check", "--working", "--json"}) })
	if code != 1 || !strings.Contains(out, `"mode": "working"`) || !strings.Contains(out, "js-debugger") {
		t.Errorf("check --working deveria bloquear (code=%d): %s", code, out)
	}

	// suggest --commit não pode commitar o que a checagem bloqueia.
	gitIn(t, dir, "add", "novo.js")
	if code := run([]string{"suggest", "--commit"}); code != 1 {
		t.Errorf("suggest --commit bloqueado = %d, esperado 1", code)
	}
	cmd := exec.Command("git", "rev-list", "--count", "HEAD")
	cmd.Dir = dir
	count, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(count)) != "1" {
		t.Errorf("nenhum commit deveria ter sido criado: %s %v", count, err)
	}

	// Corrigido, o commit sai.
	if err := os.WriteFile(filepath.Join(dir, "novo.js"), []byte("const b = 2;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "novo.js")
	if code := run([]string{"suggest", "--commit"}); code != 0 {
		t.Errorf("suggest --commit limpo = %d, esperado 0", code)
	}
	cmd = exec.Command("git", "rev-list", "--count", "HEAD")
	cmd.Dir = dir
	count, _ = cmd.Output()
	if strings.TrimSpace(string(count)) != "2" {
		t.Errorf("commit limpo deveria ter sido criado: %s", count)
	}

	// --range enxerga o commit anterior.
	out, code = captureStdout(t, func() int { return run([]string{"check", "--range", "HEAD~1..HEAD", "--json"}) })
	if code != 0 || !strings.Contains(out, `"mode": "range"`) || !strings.Contains(out, `"range": "HEAD~1..HEAD"`) {
		t.Errorf("check --range inesperado (code=%d): %s", code, out)
	}
}
