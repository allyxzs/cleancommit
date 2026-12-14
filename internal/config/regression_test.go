package config

import (
	"os"
	"path/filepath"
	"testing"
)

func loadString(t *testing.T, content string) (*Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(p)
}

func TestTrailingGarbageRejected(t *testing.T) {
	if _, err := loadString(t, `{"fail_on":"error"} LIXO`); err == nil {
		t.Error("conteúdo depois do JSON deveria ser rejeitado")
	}
	if _, err := loadString(t, `{"fail_on":"error"}{"language":"en"}`); err == nil {
		t.Error("segundo objeto JSON deveria ser rejeitado")
	}
}

func TestEmptyValuesUseDefaults(t *testing.T) {
	cfg, err := loadString(t, `{"fail_on":"","language":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FailOn != "error" || cfg.Language != "pt" {
		t.Errorf("vazios deveriam virar padrão: %+v", cfg)
	}
}

func TestEmptyPatternsRejected(t *testing.T) {
	for _, content := range []string{
		`{"ignore_paths":[""]}`,
		`{"allow_files":["!"]}`,
		`{"disable":[" "]}`,
		`{"rules":[{"id":"x","pattern":"y","paths":[""]}]}`,
	} {
		if _, err := loadString(t, content); err == nil {
			t.Errorf("deveria rejeitar %s", content)
		}
	}
}
