package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Teste", "GIT_AUTHOR_EMAIL=teste@example.com",
		"GIT_COMMITTER_NAME=Teste", "GIT_COMMITTER_EMAIL=teste@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	return dir
}

func openRepo(t *testing.T, dir string) *Repo {
	t.Helper()
	// Open usa o diretório atual; nos testes apontamos direto para a raiz.
	return &Repo{Root: dir}
}

func pathsOf(files []*FileChange) map[string]*FileChange {
	out := map[string]*FileChange{}
	for _, f := range files {
		out[f.Path] = f
	}
	return out
}

func TestWorkingIncludesUntracked(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "app.js", "const a = 1;\n")
	writeFile(t, dir, ".gitignore", "ignorado.log\n")
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-qm", "base")

	writeFile(t, dir, "novo.js", "debugger;\n")
	writeFile(t, dir, "ignorado.log", "debugger;\n")
	writeFile(t, dir, "foto.png", "PNG\x00\x01\x02")
	writeFile(t, dir, "app.js", "const a = 2;\n")

	files, err := openRepo(t, dir).Changes(Working)
	if err != nil {
		t.Fatal(err)
	}
	byPath := pathsOf(files)
	novo, ok := byPath["novo.js"]
	if !ok || novo.Status != StatusAdded || len(novo.Added) != 1 || novo.Added[0].Text != "debugger;" {
		t.Errorf("arquivo não rastreado deveria entrar no --working: %+v", files)
	}
	if _, ok := byPath["ignorado.log"]; ok {
		t.Error("arquivo ignorado pelo .gitignore não pode entrar")
	}
	if foto, ok := byPath["foto.png"]; !ok || !foto.Binary {
		t.Errorf("binário não rastreado deveria ser marcado binário: %+v", byPath["foto.png"])
	}
	if _, ok := byPath["app.js"]; !ok {
		t.Error("modificação rastreada deveria continuar aparecendo")
	}
}

func TestWorkingInFreshRepoSeesStaged(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.js", "debugger;\n")
	gitCmd(t, dir, "add", "a.js")
	writeFile(t, dir, "b.js", "console.log(1);\n")

	files, err := openRepo(t, dir).Changes(Working)
	if err != nil {
		t.Fatal(err)
	}
	byPath := pathsOf(files)
	if _, ok := byPath["a.js"]; !ok {
		t.Errorf("sem HEAD, --working deveria ver o que está em stage: %+v", files)
	}
	if _, ok := byPath["b.js"]; !ok {
		t.Errorf("sem HEAD, --working deveria ver não rastreados: %+v", files)
	}
}

func TestChangesRange(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.js", "const a = 1;\n")
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-qm", "base")
	writeFile(t, dir, "a.js", "debugger;\n")
	writeFile(t, dir, "b.js", "const b = 2;\n")
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-qm", "segundo")

	repo := openRepo(t, dir)
	for _, spec := range []string{"HEAD~1..HEAD", "HEAD~1...HEAD", "HEAD~1"} {
		rng, err := repo.ParseRange(spec)
		if err != nil {
			t.Fatalf("%s: %v", spec, err)
		}
		files, err := repo.ChangesRange(rng)
		if err != nil {
			t.Fatalf("%s: %v", spec, err)
		}
		byPath := pathsOf(files)
		if a, ok := byPath["a.js"]; !ok || len(a.Added) != 1 || a.Added[0].Text != "debugger;" {
			t.Errorf("%s: a.js inesperado: %+v", spec, byPath["a.js"])
		}
		if b, ok := byPath["b.js"]; !ok || b.Status != StatusAdded || b.Size == 0 {
			t.Errorf("%s: b.js inesperado: %+v", spec, byPath["b.js"])
		}
	}
	for _, spec := range []string{"", "nao-existe..HEAD", "--upload-pack=touch", "HEAD..--help"} {
		if _, err := repo.ParseRange(spec); err == nil {
			t.Errorf("range %q deveria ser rejeitado", spec)
		}
	}
}

func TestSpacedFilenameWhitespaceOnly(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "meu arquivo.txt", "linha um\nlinha dois\n")
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-qm", "base")
	writeFile(t, dir, "meu arquivo.txt", "linha um\n    linha dois\n")
	gitCmd(t, dir, "add", ".")

	files, err := openRepo(t, dir).Changes(Staged)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "meu arquivo.txt" {
		t.Fatalf("caminho com espaço inesperado: %+v", files)
	}
	if !files[0].WhitespaceOnly {
		t.Error("mudança só de indentação em arquivo com espaço deveria ser detectada")
	}
}

func TestParseDiffQuotedAndDeletedPaths(t *testing.T) {
	diff := "diff --git \"a/com\\ttab.txt\" \"b/com\\ttab.txt\"\n" +
		"--- \"a/com\\ttab.txt\"\n" +
		"+++ \"b/com\\ttab.txt\"\n" +
		"@@ -1 +1 @@\n-old\n+new\n" +
		"diff --git a/apagado com espaco.txt b/apagado com espaco.txt\n" +
		"deleted file mode 100644\n" +
		"--- a/apagado com espaco.txt\t\n" +
		"+++ /dev/null\n" +
		"@@ -1 +0,0 @@\n-adeus\n"
	files := ParseDiff(diff)
	if len(files) != 2 {
		t.Fatalf("esperava 2 arquivos, veio %d", len(files))
	}
	if files[0].Path != "com\ttab.txt" {
		t.Errorf("caminho citado não foi desfeito: %q", files[0].Path)
	}
	if files[1].Status != StatusDeleted || files[1].Path != "apagado com espaco.txt" {
		t.Errorf("apagado com espaço inesperado: %+v", files[1])
	}
}
