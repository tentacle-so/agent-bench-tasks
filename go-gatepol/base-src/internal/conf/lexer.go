// Package conf parses the gatepol configuration language.
//
//	# comment
//	defaults {
//	  limit /export 10/min burst 2
//	  timeout 30s
//	  header X-Served-By "gatepol edge"
//	}
//	tenant acme {
//	  limit /export 5/min
//	  allow 10.0.0.0/8
//	}
//
// A file has at most one defaults block and any number of tenant blocks. Each statement is one line: a keyword
// followed by arguments. Arguments are bare words or double-quoted strings (\" and \\ escapes).
package conf

import (
	"fmt"
	"strings"
	"unicode"
)

type tokKind int

const (
	tWord tokKind = iota
	tString
	tLBrace
	tRBrace
	tNewline
	tEOF
)

func (k tokKind) String() string {
	return [...]string{"word", "string", "'{'", "'}'", "newline", "end of file"}[k]
}

type token struct {
	kind tokKind
	text string
	line int
	col  int
}

// SyntaxError is a parse error with its position.
type SyntaxError struct {
	Line, Col int
	Msg       string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("conf:%d:%d: %s", e.Line, e.Col, e.Msg) }

type lexer struct {
	src       []rune
	pos       int
	line, col int
}

func newLexer(src string) *lexer { return &lexer{src: []rune(src), line: 1, col: 1} }

func (l *lexer) peekRune() rune {
	if l.pos >= len(l.src) {
		return 0
	}
	return l.src[l.pos]
}

func (l *lexer) next() rune {
	r := l.src[l.pos]
	l.pos++
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return r
}

func (l *lexer) errf(line, col int, f string, a ...any) error {
	return &SyntaxError{Line: line, Col: col, Msg: fmt.Sprintf(f, a...)}
}

func isWordRune(r rune) bool {
	return r != 0 && !unicode.IsSpace(r) && r != '{' && r != '}' && r != '"' && r != '#'
}

// tokens lexes the whole input.
func (l *lexer) tokens() ([]token, error) {
	var out []token
	for {
		r := l.peekRune()
		line, col := l.line, l.col
		switch {
		case r == 0:
			out = append(out, token{kind: tEOF, line: line, col: col})
			return out, nil
		case r == '\n':
			l.next()
			out = append(out, token{kind: tNewline, line: line, col: col})
		case unicode.IsSpace(r):
			l.next()
		case r == '#':
			for l.peekRune() != '\n' && l.peekRune() != 0 {
				l.next()
			}
		case r == '{':
			l.next()
			out = append(out, token{kind: tLBrace, text: "{", line: line, col: col})
		case r == '}':
			l.next()
			out = append(out, token{kind: tRBrace, text: "}", line: line, col: col})
		case r == '"':
			l.next()
			var b strings.Builder
			for {
				c := l.peekRune()
				if c == 0 || c == '\n' {
					return nil, l.errf(line, col, "unterminated string")
				}
				l.next()
				if c == '"' {
					break
				}
				if c == '\\' {
					e := l.peekRune()
					if e != '"' && e != '\\' {
						return nil, l.errf(l.line, l.col, "invalid escape \\%c", e)
					}
					l.next()
					c = e
				}
				b.WriteRune(c)
			}
			out = append(out, token{kind: tString, text: b.String(), line: line, col: col})
		default:
			var b strings.Builder
			for isWordRune(l.peekRune()) {
				b.WriteRune(l.next())
			}
			out = append(out, token{kind: tWord, text: b.String(), line: line, col: col})
		}
	}
}
