package analyzer

import (
	"strings"
	"testing"

	"cleancommit/internal/config"
	"cleancommit/internal/git"
)

func analyze(t *testing.T, cfg *config.Config, files ...*git.FileChange) *Result {
	t.Helper()
	an, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return an.Analyze(files)
}

func TestForbiddenBeatsBuiltinAndAllow(t *testing.T) {
	cfg := config.Default()
	cfg.AllowFiles = []string{"*.log"}
	cfg.ForbiddenFiles = []config.ForbiddenFile{{Pattern: "*.log", Severity: "error", Message: "log proibido"}}
	res := analyze(t, cfg, &git.FileChange{Path: "debug.log", Status: git.StatusAdded})
	if !hasRule(res, "forbidden-file") || hasRule(res, "log-file") {
		t.Fatalf("forbidden error deveria vencer o aviso embutido e o allow_files: %+v", res.Findings)
	}
	if !res.Blocked("error") {
		t.Error("deveria bloquear")
	}
}

func TestLongLineIsScanned(t *testing.T) {
	long := "var x = \"" + strings.Repeat("a", 5000) + "\"; debugger;"
	res := analyze(t, config.Default(), &git.FileChange{
		Path: "long.js", Status: git.StatusModified,
		Added: []git.AddedLine{{No: 1, Text: long}},
	})
	if !hasRule(res, "js-debugger") {
		t.Errorf("linha longa não pode pular a análise: %+v", res.Findings)
	}
}

func TestIgnoreTagNeedsBoundary(t *testing.T) {
	res := analyze(t, config.Default(), &git.FileChange{
		Path: "a.js", Status: git.StatusModified,
		Added: []git.AddedLine{
			{No: 1, Text: "console.log(1) // cleancommit:ignoreXYZ"},
			{No: 2, Text: "console.log(2) // cleancommit:ignore=outra, js-console"},
			{No: 3, Text: "console.log(3) // cleancommit:ignore"},
		},
	})
	n := 0
	for _, f := range res.Findings {
		if f.Rule == "js-console" {
			n++
			if f.Line != 1 {
				t.Errorf("só a linha 1 deveria disparar, veio a %d", f.Line)
			}
		}
	}
	if n != 1 {
		t.Errorf("esperava 1 achado, veio %d: %+v", n, res.Findings)
	}
}

func TestGlobClassesAndNegation(t *testing.T) {
	cfg := config.Default()
	cfg.IgnorePaths = []string{"src/[ab].js", "docs/**", "!docs/guia.md"}
	res := analyze(t, cfg,
		&git.FileChange{Path: "src/a.js", Status: git.StatusModified, Added: []git.AddedLine{{No: 1, Text: "debugger;"}}},
		&git.FileChange{Path: "src/c.js", Status: git.StatusModified, Added: []git.AddedLine{{No: 1, Text: "debugger;"}}},
		&git.FileChange{Path: "docs/rascunho.md", Status: git.StatusModified, Added: []git.AddedLine{{No: 1, Text: "<<<<<<< HEAD"}}},
		&git.FileChange{Path: "docs/guia.md", Status: git.StatusModified, Added: []git.AddedLine{{No: 1, Text: "<<<<<<< HEAD"}}},
	)
	files := map[string]bool{}
	for _, f := range res.Findings {
		files[f.File] = true
	}
	if files["src/a.js"] || files["docs/rascunho.md"] {
		t.Errorf("ignore_paths com classe/** deveria ignorar: %+v", res.Findings)
	}
	if !files["src/c.js"] || !files["docs/guia.md"] {
		t.Errorf("negação !docs/guia.md deveria reativar o arquivo: %+v", res.Findings)
	}
	if _, err := GlobToRegexp("src/[ab.js"); err == nil {
		t.Error("classe sem fechamento deveria ser erro")
	}
	if _, err := GlobToRegexp(""); err == nil {
		t.Error("padrão vazio deveria ser erro")
	}
}

func TestUnknownDisableAndCustomCollision(t *testing.T) {
	cfg := config.Default()
	cfg.Disable = []string{"regra-que-nao-existe"}
	if _, err := New(cfg); err == nil {
		t.Error("disable desconhecido deveria ser erro, não silêncio")
	}
	cfg = config.Default()
	cfg.Rules = []config.CustomRule{{ID: "js-console", Pattern: "foo"}}
	if _, err := New(cfg); err == nil {
		t.Error("id customizado colidindo com embutida deveria ser erro")
	}
}

func TestHardcodedSecretVariants(t *testing.T) {
	cases := []struct {
		path, line string
		want       bool
	}{
		{"cfg.yaml", "password: hunter2hunter2", true},
		{"app.env", "API_KEY=abc123def456ghi", true},
		{"a.js", `const password = "supersecret99";`, true},
		{"a.js", `const password = "changeme123";`, false},
		{"a.js", `const token = process.env.TOKEN_VALUE;`, false},
		{"a.py", "secret = os.environ.get('SECRET')", false},
		{"a.js", "const token = configDoUsuarioAtual;", false},
		{"a.yaml", "password: ${DB_PASSWORD}", false},
	}
	for _, c := range cases {
		res := analyze(t, config.Default(), &git.FileChange{
			Path: c.path, Status: git.StatusModified,
			Added: []git.AddedLine{{No: 1, Text: c.line}},
		})
		if got := hasRule(res, "hardcoded-secret"); got != c.want {
			t.Errorf("%q: hardcoded-secret=%v, esperado %v (%+v)", c.line, got, c.want, res.Findings)
		}
	}
}

func TestNewSecretRulesAndSnippetDoesNotLeak(t *testing.T) {
	aws := "AKIA" + strings.Repeat("A", 16)
	line := `const password = "supersecret99"; const k = "` + aws + `";`
	res := analyze(t, config.Default(), &git.FileChange{
		Path: "s.js", Status: git.StatusModified,
		Added: []git.AddedLine{{No: 1, Text: line}},
	})
	if !hasRule(res, "aws-access-key") {
		t.Fatalf("chave AWS deveria disparar: %+v", res.Findings)
	}
	for _, f := range res.Findings {
		if strings.Contains(f.Snippet, "supersecret99") || strings.Contains(f.Snippet, aws) {
			t.Errorf("snippet vazou segredo: %q", f.Snippet)
		}
	}

	secrets := map[string]string{
		"jwt-token":      "eyJ" + strings.Repeat("a", 12) + ".eyJ" + strings.Repeat("b", 12) + "." + strings.Repeat("c", 12),
		"google-api-key": "AIza" + strings.Repeat("a", 35),
		"stripe-key":     "sk_live_" + strings.Repeat("a", 20),
		"npm-token":      "npm_" + strings.Repeat("a", 36),
	}
	for rule, value := range secrets {
		res := analyze(t, config.Default(), &git.FileChange{
			Path: "s.txt", Status: git.StatusModified,
			Added: []git.AddedLine{{No: 1, Text: "valor=" + value}},
		})
		if !hasRule(res, rule) {
			t.Errorf("regra %s deveria disparar", rule)
		}
		for _, f := range res.Findings {
			if strings.Contains(f.Snippet, value) {
				t.Errorf("snippet de %s vazou o valor", rule)
			}
		}
	}
}

func TestDebuggerInlineFocusedInDocsConflictDiff3(t *testing.T) {
	res := analyze(t, config.Default(),
		&git.FileChange{Path: "a.js", Status: git.StatusModified, Added: []git.AddedLine{
			{No: 1, Text: "if (x) { debugger; }"},
			{No: 2, Text: "fit('caso', () => {})"},
		}},
		&git.FileChange{Path: "guia.md", Status: git.StatusModified, Added: []git.AddedLine{
			{No: 1, Text: "it.only('exemplo na documentação', () => {})"},
			{No: 2, Text: "||||||| base"},
		}},
	)
	for _, rule := range []string{"js-debugger", "js-focused-test", "conflict-marker"} {
		if !hasRule(res, rule) {
			t.Errorf("regra %s deveria disparar: %+v", rule, res.Findings)
		}
	}
	for _, f := range res.Findings {
		if f.Rule == "js-focused-test" && f.File == "guia.md" {
			t.Error("exemplo de .only em documentação não deveria disparar")
		}
	}
}
