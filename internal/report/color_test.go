package report

import (
	"os"
	"testing"
)

func TestColorEnvSemantics(t *testing.T) {
	for _, name := range []string{"NO_COLOR", "FORCE_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "TERM"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv("FORCE_COLOR", "0")
	if ColorEnabled(false, os.Stdout) {
		t.Error("FORCE_COLOR=0 não pode forçar cor")
	}
	t.Setenv("FORCE_COLOR", "1")
	if !ColorEnabled(false, os.Stdout) {
		t.Error("FORCE_COLOR=1 deveria forçar cor")
	}
	if ColorEnabled(true, os.Stdout) {
		t.Error("--no-color vence FORCE_COLOR")
	}
	os.Unsetenv("FORCE_COLOR")
	t.Setenv("NO_COLOR", "")
	if ColorEnabled(false, os.Stdout) {
		t.Error("NO_COLOR presente (mesmo vazio) desativa cor")
	}
	os.Unsetenv("NO_COLOR")
	t.Setenv("CLICOLOR_FORCE", "1")
	if !ColorEnabled(false, os.Stdout) {
		t.Error("CLICOLOR_FORCE=1 deveria forçar cor")
	}
}
