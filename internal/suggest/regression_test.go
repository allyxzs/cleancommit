package suggest

import (
	"strings"
	"testing"

	"cleancommit/internal/git"
)

func TestNilHandlingIsNotFix(t *testing.T) {
	files := []*git.FileChange{{
		Path: "internal/api/handler.go", Status: git.StatusModified,
		Added:   []git.AddedLine{{No: 1, Text: "if err != nil { return err }"}},
		Removed: 1,
	}}
	if s := Build(files, "main", "pt"); s.Type == "fix" {
		t.Errorf("nil/error genérico não é sinal de fix: %q", s.Header())
	}
}

func TestGeneratedOnlyScope(t *testing.T) {
	snap := Build([]*git.FileChange{{Path: "tela.snap", Status: git.StatusModified, Added: lines(3)}}, "", "pt")
	if snap.Type != "chore" || snap.Scope == "deps" {
		t.Errorf("snapshot não é dependência: %q", snap.Header())
	}
	lock := Build([]*git.FileChange{{Path: "bun.lock", Status: git.StatusModified, Added: lines(3)}}, "", "pt")
	if got := lock.Header(); got != "chore(deps): atualiza dependências" {
		t.Errorf("bun.lock deveria ser chore(deps): %q", got)
	}
}

func TestReleaseBranchIsNotTicket(t *testing.T) {
	files := []*git.FileChange{{Path: "src/api/user.ts", Status: git.StatusModified, Added: lines(2), Removed: 1}}
	if s := Build(files, "release-2026-12", "pt"); s.Footer != "" {
		t.Errorf("ano de release não é issue: %q", s.Footer)
	}
	if s := Build(files, "fix/123-login", "pt"); s.Footer != "Refs: #123" {
		t.Errorf("issue de verdade deveria continuar: %q", s.Footer)
	}
}

func TestBinaryBodyAndHugeScope(t *testing.T) {
	files := []*git.FileChange{
		{Path: "assets/logo.png", Status: git.StatusModified, Binary: true},
		{Path: "assets/icone.png", Status: git.StatusModified, Binary: true},
	}
	if body := Build(files, "", "pt").Body; !strings.Contains(body, "(binário)") {
		t.Errorf("corpo deveria marcar binário: %q", body)
	}
	long := "internal/" + strings.Repeat("modulo-muito-longo-", 6) + "/arquivo.go"
	s := Build([]*git.FileChange{{Path: long, Status: git.StatusModified, Added: lines(2)}}, "", "pt")
	if n := len([]rune(s.Header())); n > maxHeader {
		t.Errorf("cabeçalho com %d caracteres (limite %d): %q", n, maxHeader, s.Header())
	}
}
