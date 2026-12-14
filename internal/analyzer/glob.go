package analyzer

import (
	"fmt"
	"regexp"
	"strings"
)

// GlobToRegexp converte um padrão estilo .gitignore em expressão regular.
//
//	*.log          qualquer arquivo .log, em qualquer pasta
//	node_modules/  qualquer pasta com esse nome (e tudo dentro dela)
//	docs/legacy/** caminho a partir da raiz do repositório
//	src/**/*.go    ** casa zero ou mais pastas
//	src/[ab].js    classe de caracteres, como no .gitignore ([!a] nega)
func GlobToRegexp(pattern string) (*regexp.Regexp, error) {
	p := strings.TrimSpace(pattern)
	if p == "" || p == "/" {
		return nil, fmt.Errorf("padrão vazio")
	}
	p = strings.ReplaceAll(p, "\\", "/")
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")
	anchored := strings.Contains(p, "/")
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return nil, fmt.Errorf("padrão vazio")
	}

	var b strings.Builder
	if anchored {
		b.WriteString("^")
	} else {
		b.WriteString("(?:^|.*/)")
	}
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				if i+2 < len(p) && p[i+2] == '/' {
					b.WriteString("(?:.*/)?")
					i += 2
				} else {
					b.WriteString(".*")
					i++
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '[':
			class, n, err := parseClass(p[i:])
			if err != nil {
				return nil, fmt.Errorf("padrão %q: %w", pattern, err)
			}
			b.WriteString(class)
			i += n - 1
		default:
			b.WriteString(regexp.QuoteMeta(p[i : i+1]))
		}
	}
	if dirOnly {
		b.WriteString("/.*")
	} else {
		b.WriteString("$")
	}
	return regexp.Compile(b.String())
}

// parseClass converte "[abc]", "[a-z]" ou "[!abc]" numa classe regex.
// Devolve a classe e quantos bytes do padrão ela consumiu.
func parseClass(p string) (string, int, error) {
	i := 1
	negate := false
	if i < len(p) && (p[i] == '!' || p[i] == '^') {
		negate = true
		i++
	}
	var body strings.Builder
	if i < len(p) && p[i] == ']' { // ] literal logo no início
		body.WriteString("\\]")
		i++
	}
	for i < len(p) && p[i] != ']' {
		c := p[i]
		if c == '/' {
			return "", 0, fmt.Errorf("classe de caracteres não pode conter /")
		}
		if strings.ContainsRune(`\^$.*+?()|{}`, rune(c)) {
			body.WriteByte('\\')
		}
		body.WriteByte(c)
		i++
	}
	if i >= len(p) {
		return "", 0, fmt.Errorf("classe de caracteres sem ] de fechamento")
	}
	if body.Len() == 0 {
		return "", 0, fmt.Errorf("classe de caracteres vazia")
	}
	if negate {
		return "[^/" + body.String() + "]", i + 1, nil
	}
	return "[" + body.String() + "]", i + 1, nil
}

// globSet é uma lista ordenada de padrões, com negação estilo .gitignore:
// um padrão "!x" desfaz o casamento dos anteriores, e o último que casa decide.
type globSet []globPattern

type globPattern struct {
	re  *regexp.Regexp
	neg bool
}

func compileGlobs(patterns []string) (globSet, error) {
	out := make(globSet, 0, len(patterns))
	for _, p := range patterns {
		trimmed := strings.TrimSpace(p)
		neg := strings.HasPrefix(trimmed, "!")
		if neg {
			trimmed = strings.TrimSpace(trimmed[1:])
		}
		re, err := GlobToRegexp(trimmed)
		if err != nil {
			return nil, err
		}
		out = append(out, globPattern{re: re, neg: neg})
	}
	return out, nil
}

func (s globSet) match(path string) bool {
	matched := false
	for _, p := range s {
		if p.re.MatchString(path) {
			matched = !p.neg
		}
	}
	return matched
}
