// Package hooks instala e remove os Git hooks do CleanCommit.
package hooks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	markerStart = "# >>> cleancommit >>>"
	markerEnd   = "# <<< cleancommit <<<"
)

// Nomes de hooks suportados.
const (
	PreCommit        = "pre-commit"
	PrepareCommitMsg = "prepare-commit-msg"
)

func block(name string) string {
	var body string
	switch name {
	case PrepareCommitMsg:
		body = `  cleancommit hook-msg "$1" "$2" || true`
	default:
		body = `  cleancommit check --hook || exit $?`
	}
	return markerStart + "\n" +
		`if [ "${CLEANCOMMIT_SKIP:-0}" != "1" ] && command -v cleancommit >/dev/null 2>&1; then` + "\n" +
		body + "\n" +
		"fi\n" +
		markerEnd + "\n"
}

// Install cria ou atualiza o bloco do CleanCommit em um hook.
// Retorna "criado", "atualizado" ou "anexado".
func Install(path, name string, force bool) (string, error) {
	blk := block(name)
	existing, err := os.ReadFile(path)
	var content, action string
	mode := os.FileMode(0o755)

	switch {
	case err != nil && os.IsNotExist(err):
		content, action = "#!/bin/sh\n"+blk, "criado"
	case err != nil:
		return "", err
	case strings.TrimSpace(string(existing)) == "":
		content, action = "#!/bin/sh\n"+blk, "criado"
	case strings.Contains(string(existing), markerStart):
		if _, _, ok := blockBounds(string(existing)); !ok {
			return "", fmt.Errorf("o hook %s tem um bloco do CleanCommit incompleto (sem %q); corrija ou apague o bloco manualmente", name, markerEnd)
		}
		content, action = replaceBlock(string(existing), blk), "atualizado"
	default:
		if !force {
			return "", fmt.Errorf("já existe um hook %s que não é do CleanCommit (use --force para anexar o bloco ao final dele)", name)
		}
		if shell := shebangShell(string(existing)); shell == "" {
			return "", errors.New("o hook existente não é um script de shell compatível (sh/bash/zsh); adicione manualmente a chamada `cleancommit check --hook`")
		}
		text := string(existing)
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		content, action = text+blk, "anexado"
	}
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm() | 0o100 // preserva permissões, garante execução
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		return "", err
	}
	// WriteFile não muda o modo de um arquivo que já existe.
	if err := os.Chmod(path, mode); err != nil {
		return "", err
	}
	return action, nil
}

// shebangShell devolve o shell do shebang se ele for compatível com o bloco
// POSIX do CleanCommit; "" caso contrário (fish, csh, python...).
func shebangShell(text string) string {
	if !strings.HasPrefix(text, "#!") {
		return ""
	}
	first := text
	if i := strings.Index(text, "\n"); i >= 0 {
		first = text[:i]
	}
	fields := strings.Fields(strings.TrimPrefix(first, "#!"))
	if len(fields) == 0 {
		return ""
	}
	interp := filepath.Base(fields[0])
	if interp == "env" {
		interp = ""
		for _, f := range fields[1:] {
			if !strings.HasPrefix(f, "-") && !strings.Contains(f, "=") {
				interp = filepath.Base(f)
				break
			}
		}
	}
	switch interp {
	case "sh", "bash", "dash", "ash", "ksh", "zsh":
		return interp
	}
	return ""
}

// Uninstall remove o bloco do CleanCommit. Devolve false se não havia bloco.
func Uninstall(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	text := string(data)
	if !strings.Contains(text, markerStart) {
		return false, nil
	}
	if _, _, ok := blockBounds(text); !ok {
		return false, fmt.Errorf("bloco do CleanCommit incompleto em %s (sem %q); corrija ou apague o bloco manualmente", filepath.Base(path), markerEnd)
	}
	rest := removeBlock(text)
	if t := strings.TrimSpace(rest); t == "" || t == "#!/bin/sh" {
		return true, os.Remove(path)
	}
	mode := os.FileMode(0o755)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.WriteFile(path, []byte(rest), mode); err != nil {
		return false, err
	}
	return true, os.Chmod(path, mode)
}

// Installed informa se o hook contém o bloco do CleanCommit.
func Installed(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), markerStart)
}

func blockBounds(s string) (start, end int, ok bool) {
	start = strings.Index(s, markerStart)
	if start < 0 {
		return 0, 0, false
	}
	rel := strings.Index(s[start:], markerEnd)
	if rel < 0 {
		return 0, 0, false
	}
	end = start + rel + len(markerEnd)
	if end < len(s) && s[end] == '\n' {
		end++
	}
	return start, end, true
}

func removeBlock(s string) string {
	start, end, ok := blockBounds(s)
	if !ok {
		return s
	}
	return s[:start] + s[end:]
}

func replaceBlock(s, blk string) string {
	start, end, ok := blockBounds(s)
	if !ok {
		return s + blk
	}
	return s[:start] + blk + s[end:]
}

// PrefillMessage grava a mensagem sugerida no arquivo de mensagem do commit
// (usado pelo hook prepare-commit-msg), sem sobrescrever mensagens existentes.
func PrefillMessage(file, source, message string) error {
	switch source {
	case "message", "merge", "squash", "commit":
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			return nil // já existe uma mensagem
		}
	}
	out := message + "\n\n# Mensagem sugerida pelo CleanCommit. Edite à vontade.\n" + string(data)
	return os.WriteFile(file, []byte(out), 0o644)
}
