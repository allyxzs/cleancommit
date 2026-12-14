// Package git encapsula as chamadas ao binário git e o parsing dos diffs.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// emptyTree é a árvore vazia do Git: comparar o diretório de trabalho com
// ela inclui arquivos em stage mesmo num repositório ainda sem commits.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// maxUntrackedContent limita a leitura linha a linha de arquivos não
// rastreados no modo --working. Acima disso o arquivo ainda passa pelas
// regras de arquivo (tamanho, .env, proibidos), mas o conteúdo não é lido.
const maxUntrackedContent = 8 << 20

// Repo representa o repositório Git que contém o diretório atual.
type Repo struct {
	Root string
}

// Mode define qual conjunto de alterações será analisado.
type Mode int

const (
	// Staged analisa o que está no stage (o que entraria no próximo commit).
	Staged Mode = iota
	// Working analisa o diretório de trabalho contra o HEAD.
	Working
)

// Open localiza o repositório a partir do diretório atual.
func Open() (*Repo, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, errors.New("git não encontrado no PATH")
	}
	out, err := run("", "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, errors.New("este diretório não está dentro de um repositório Git")
	}
	return &Repo{Root: strings.TrimSpace(out)}, nil
}

func run(dir string, args ...string) (string, error) {
	full := append([]string{"-c", "core.quotepath=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

// Run executa um comando git na raiz do repositório.
func (r *Repo) Run(args ...string) (string, error) {
	return run(r.Root, args...)
}

// Branch devolve o nome da branch atual ("" em HEAD destacado).
func (r *Repo) Branch() string {
	out, err := r.Run("symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// HasHead informa se já existe ao menos um commit.
func (r *Repo) HasHead() bool {
	_, err := r.Run("rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

// HookPath devolve o caminho absoluto de um hook, respeitando core.hooksPath.
func (r *Repo) HookPath(name string) (string, error) {
	out, err := r.Run("rev-parse", "--git-path", "hooks/"+name)
	if err != nil {
		return "", err
	}
	p := strings.TrimSpace(out)
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.Root, p)
	}
	return p, nil
}

// Commit cria um commit usando cada mensagem como um parágrafo (-m).
func (r *Repo) Commit(messages ...string) error {
	args := []string{"commit"}
	for _, m := range messages {
		if m != "" {
			args = append(args, "-m", m)
		}
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = r.Root
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func diffBase() []string {
	return []string{
		"diff", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/",
	}
}

// Range é um intervalo de commits já validado (A..B, A...B ou só A = A..HEAD).
type Range struct {
	Spec     string
	From     string
	To       string
	ThreeDot bool
}

func (r *Repo) validRev(rev string) bool {
	if rev == "" || strings.HasPrefix(rev, "-") || strings.ContainsAny(rev, " \t\n\r") {
		return false
	}
	_, err := r.Run("rev-parse", "--verify", "-q", "--end-of-options", rev+"^{commit}")
	return err == nil
}

// ParseRange interpreta e valida um intervalo no formato do git log/diff.
func (r *Repo) ParseRange(spec string) (*Range, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, errors.New("--range vazio (use A..B, A...B ou uma revisão)")
	}
	rng := &Range{Spec: spec, From: spec, To: "HEAD"}
	if i := strings.Index(spec, "..."); i >= 0 {
		rng.From, rng.To, rng.ThreeDot = spec[:i], spec[i+3:], true
	} else if i := strings.Index(spec, ".."); i >= 0 {
		rng.From, rng.To = spec[:i], spec[i+2:]
	}
	if rng.From == "" {
		rng.From = "HEAD"
	}
	if rng.To == "" {
		rng.To = "HEAD"
	}
	for _, rev := range []string{rng.From, rng.To} {
		if !r.validRev(rev) {
			return nil, fmt.Errorf("--range: revisão inválida ou inexistente: %q", rev)
		}
	}
	return rng, nil
}

func (rng *Range) diffArgs() []string {
	if rng.ThreeDot {
		return []string{rng.From + "..." + rng.To}
	}
	return []string{rng.From, rng.To}
}

// Changes lê as alterações do modo escolhido e devolve uma lista de arquivos.
// No modo Working, arquivos não rastreados (e não ignorados) entram como
// adicionados: é o que um `git add .` colocaria no próximo commit.
func (r *Repo) Changes(mode Mode) ([]*FileChange, error) {
	switch mode {
	case Staged:
		return r.changes([]string{"--cached"}, ":", false)
	default: // Working
		base := emptyTree
		if r.HasHead() {
			base = "HEAD"
		}
		return r.changes([]string{base}, "", true)
	}
}

// ChangesRange lê as alterações entre dois commits.
func (r *Repo) ChangesRange(rng *Range) ([]*FileChange, error) {
	return r.changes(rng.diffArgs(), rng.To+":", false)
}

func (r *Repo) changes(diffArgs []string, sizePrefix string, untracked bool) ([]*FileChange, error) {
	args := append(diffBase(), "-M", "--unified=0")
	args = append(args, diffArgs...)
	out, err := r.Run(args...)
	if err != nil {
		return nil, err
	}
	files := ParseDiff(out)

	if untracked {
		extra, err := r.untrackedFiles(files)
		if err != nil {
			return nil, err
		}
		files = append(files, extra...)
	}
	if len(files) == 0 {
		return files, nil
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })

	all, okAll := r.numstat(diffArgs, false)
	ws, okWs := r.numstat(diffArgs, true)
	for _, f := range files {
		if f.Status == StatusDeleted {
			continue
		}
		if f.Size == 0 {
			f.Size = r.blobSize(f.Path, sizePrefix)
		}
		if okAll && okWs && f.Status == StatusModified && !f.Binary {
			a, found := all[f.Path]
			if !found || a.added+a.removed == 0 {
				continue
			}
			w, found := ws[f.Path]
			if !found || w.added+w.removed == 0 {
				f.WhitespaceOnly = true
			}
		}
	}
	return files, nil
}

// untrackedFiles lista arquivos não rastreados e não ignorados, com o
// conteúdo como linhas adicionadas (binários e arquivos enormes, sem linhas).
func (r *Repo) untrackedFiles(known []*FileChange) ([]*FileChange, error) {
	out, err := r.Run("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, f := range known {
		seen[f.Path] = true
	}
	var files []*FileChange
	for _, path := range strings.Split(out, "\x00") {
		if path == "" || seen[path] {
			continue
		}
		f := &FileChange{Path: path, Status: StatusAdded}
		full := filepath.Join(r.Root, filepath.FromSlash(path))
		st, err := os.Lstat(full)
		if err != nil {
			continue // sumiu entre o ls-files e a leitura
		}
		switch {
		case st.Mode()&os.ModeSymlink != 0:
			if target, err := os.Readlink(full); err == nil {
				f.Added = []AddedLine{{No: 1, Text: target}}
				f.Size = int64(len(target))
			}
		case !st.Mode().IsRegular():
			f.Binary = true // FIFO, socket, device: nunca ler
		default:
			f.Size = st.Size()
			if st.Size() <= maxUntrackedContent {
				data, err := os.ReadFile(full)
				if err != nil {
					continue
				}
				if bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
					f.Binary = true
				} else {
					f.Added = splitLines(string(data))
				}
			}
		}
		files = append(files, f)
	}
	return files, nil
}

func splitLines(content string) []AddedLine {
	if content == "" {
		return nil
	}
	parts := strings.Split(content, "\n")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	lines := make([]AddedLine, len(parts))
	for i, p := range parts {
		lines[i] = AddedLine{No: i + 1, Text: strings.TrimSuffix(p, "\r")}
	}
	return lines
}

type numstat struct {
	added, removed int
}

func (r *Repo) numstat(diffArgs []string, ignoreWhitespace bool) (map[string]numstat, bool) {
	args := append(diffBase(), "--no-renames", "--numstat", "-z")
	if ignoreWhitespace {
		args = append(args, "-w")
	}
	args = append(args, diffArgs...)
	out, err := r.Run(args...)
	if err != nil {
		return nil, false
	}
	res := map[string]numstat{}
	for _, entry := range strings.Split(out, "\x00") {
		parts := strings.SplitN(entry, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		a, errA := strconv.Atoi(parts[0])
		d, errD := strconv.Atoi(parts[1])
		if errA != nil || errD != nil {
			continue // binário
		}
		res[parts[2]] = numstat{added: a, removed: d}
	}
	return res, true
}

// blobSize devolve o tamanho do arquivo no stage (prefixo ":"), numa revisão
// (prefixo "rev:") ou no diretório de trabalho (prefixo vazio).
func (r *Repo) blobSize(path, prefix string) int64 {
	if prefix == "" {
		st, err := os.Stat(filepath.Join(r.Root, filepath.FromSlash(path)))
		if err != nil {
			return 0
		}
		return st.Size()
	}
	out, err := r.Run("cat-file", "-s", prefix+path)
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
