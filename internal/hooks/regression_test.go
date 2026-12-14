package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrokenBlockIsError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pre-commit")
	broken := "#!/bin/sh\n" + markerStart + "\necho quebrado\n"
	if err := os.WriteFile(p, []byte(broken), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(p, PreCommit, false); err == nil {
		t.Error("install sobre bloco incompleto deveria ser erro")
	}
	if _, err := Uninstall(p); err == nil {
		t.Error("uninstall de bloco incompleto deveria ser erro, não sucesso silencioso")
	}
	data, _ := os.ReadFile(p)
	if string(data) != broken {
		t.Error("arquivo não deveria ter sido alterado")
	}
}

func TestForeignShells(t *testing.T) {
	dir := t.TempDir()
	fish := filepath.Join(dir, "fish-hook")
	if err := os.WriteFile(fish, []byte("#!/usr/bin/fish\necho oi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(fish, PreCommit, true); err == nil {
		t.Error("bloco POSIX não pode ser anexado a hook fish")
	}
	bash := filepath.Join(dir, "bash-hook")
	if err := os.WriteFile(bash, []byte("#!/usr/bin/env bash\necho oi\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if act, err := Install(bash, PreCommit, true); err != nil || act != "anexado" {
		t.Fatalf("env bash deveria aceitar: %q %v", act, err)
	}
	st, err := os.Stat(bash)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o700 {
		t.Errorf("permissões deveriam ser preservadas (700), veio %o", st.Mode().Perm())
	}
	if _, err := Uninstall(bash); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(bash)
	if strings.Contains(string(data), markerStart) {
		t.Error("bloco deveria ter saído")
	}
	st, _ = os.Stat(bash)
	if st.Mode().Perm() != 0o700 {
		t.Errorf("uninstall deveria preservar 700, veio %o", st.Mode().Perm())
	}
}
