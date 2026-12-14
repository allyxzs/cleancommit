package classify

import "testing"

func TestNewLockfiles(t *testing.T) {
	cases := map[string]string{
		"bun.lock":         "package.json",
		"web/uv.lock":      "web/pyproject.toml",
		"deno.lock":        "deno.json",
		"ios/Podfile.lock": "ios/Podfile",
		"flake.lock":       "flake.nix",
	}
	for lock, manifest := range cases {
		if !IsLockfile(lock) || Of(lock) != Generated {
			t.Errorf("%s deveria ser lockfile gerado", lock)
		}
		if m, ok := Manifest(lock); !ok || m != manifest {
			t.Errorf("Manifest(%s) = %q, esperado %q", lock, m, manifest)
		}
	}
	if ms, ok := Manifests("deno.lock"); !ok || len(ms) != 2 {
		t.Errorf("deno.lock aceita deno.json ou deno.jsonc: %v", ms)
	}
	if Of("deno.jsonc") != Deps {
		t.Error("deno.jsonc é manifesto de dependências")
	}
	if Of("requirements/dev.txt") != Deps {
		t.Error("requirements/*.txt é dependências")
	}
}
