package conf

import "fmt"

// Stmt is one statement: a keyword and its arguments.
type Stmt struct {
	Keyword string
	Args    []string
	Line    int
}

func (s Stmt) String() string { return fmt.Sprintf("%s %v (line %d)", s.Keyword, s.Args, s.Line) }

// Block is a defaults or tenant block.
type Block struct {
	Kind  string // "defaults" or "tenant"
	Name  string // tenant name; empty for defaults
	Stmts []Stmt
	Line  int
}

// File is a parsed configuration.
type File struct {
	Defaults *Block   // nil when absent
	Tenants  []*Block // in file order
}

// Tenant returns the block of the named tenant, or nil.
func (f *File) Tenant(name string) *Block {
	for _, t := range f.Tenants {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// keywords and their accepted argument counts (min, max).
var arity = map[string][2]int{
	"limit":   {2, 4}, // limit ROUTE RATE [burst N]
	"unlimit": {1, 1}, // unlimit ROUTE
	"timeout": {1, 1},
	"header":  {2, 2},
	"allow":   {1, 1},
	"deny":    {1, 1},
	"plan":    {1, 1},
}

type parser struct {
	toks []token
	i    int
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) take() token {
	t := p.toks[p.i]
	p.i++
	return t
}

func (p *parser) skipNewlines() {
	for p.peek().kind == tNewline {
		p.i++
	}
}

func errAt(t token, f string, a ...any) error {
	return &SyntaxError{Line: t.line, Col: t.col, Msg: fmt.Sprintf(f, a...)}
}

// Parse parses a configuration file.
func Parse(src string) (*File, error) {
	toks, err := newLexer(src).tokens()
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	f := &File{}
	seen := map[string]bool{}
	for {
		p.skipNewlines()
		t := p.peek()
		if t.kind == tEOF {
			return f, nil
		}
		if t.kind != tWord {
			return nil, errAt(t, "expected 'defaults' or 'tenant', found %s", t.kind)
		}
		p.take()
		b := &Block{Kind: t.text, Line: t.line}
		switch t.text {
		case "defaults":
			if f.Defaults != nil {
				return nil, errAt(t, "second defaults block (first at line %d)", f.Defaults.Line)
			}
			f.Defaults = b
		case "tenant":
			n := p.take()
			if n.kind != tWord && n.kind != tString {
				return nil, errAt(n, "expected tenant name, found %s", n.kind)
			}
			if seen[n.text] {
				return nil, errAt(n, "tenant %q defined twice", n.text)
			}
			seen[n.text] = true
			b.Name = n.text
			f.Tenants = append(f.Tenants, b)
		default:
			return nil, errAt(t, "unknown block %q", t.text)
		}
		if err := p.body(b); err != nil {
			return nil, err
		}
	}
}

func (p *parser) body(b *Block) error {
	if t := p.take(); t.kind != tLBrace {
		return errAt(t, "expected '{', found %s", t.kind)
	}
	for {
		p.skipNewlines()
		t := p.take()
		switch t.kind {
		case tRBrace:
			return nil
		case tEOF:
			return errAt(t, "unexpected end of file in block opened at line %d", b.Line)
		case tWord:
		default:
			return errAt(t, "expected a statement, found %s", t.kind)
		}
		ar, ok := arity[t.text]
		if !ok {
			return errAt(t, "unknown statement %q", t.text)
		}
		s := Stmt{Keyword: t.text, Line: t.line}
		for p.peek().kind == tWord || p.peek().kind == tString {
			s.Args = append(s.Args, p.take().text)
		}
		if n := len(s.Args); n < ar[0] || n > ar[1] {
			return errAt(t, "%s: want %d..%d arguments, got %d", t.text, ar[0], ar[1], n)
		}
		if k := p.peek().kind; k != tNewline && k != tRBrace && k != tEOF {
			return errAt(p.peek(), "unexpected %s after statement", k)
		}
		b.Stmts = append(b.Stmts, s)
	}
}
