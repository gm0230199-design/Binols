// Pure-Go Lua 5.4 Recursive-Descent AST & Parser.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package lua_vm

import "fmt"

// ---- AST Nodes ----

type Stmt interface{ stmtNode() }
type Expr interface{ exprNode() }

type AssignStmt struct {
	Targets []Expr
	Values  []Expr
	IsLocal bool
	Line    int
}

type CallStmt struct {
	Call Expr
	Line int
}

type DoStmt struct{ Body []Stmt }

type IfBranch struct {
	Cond Expr
	Body []Stmt
}

type IfStmt struct {
	Branches []IfBranch
	Else     []Stmt
}

type WhileStmt struct {
	Cond Expr
	Body []Stmt
}

type RepeatStmt struct {
	Body []Stmt
	Cond Expr
}

type ForNumStmt struct {
	Var   string
	Start Expr
	Stop  Expr
	Step  Expr
	Body  []Stmt
}

type ForInStmt struct {
	Vars []string
	Iter []Expr
	Body []Stmt
}

type ReturnStmt struct{ Values []Expr }
type BreakStmt struct{}

func (*AssignStmt) stmtNode() {}
func (*CallStmt) stmtNode()   {}
func (*DoStmt) stmtNode()     {}
func (*IfStmt) stmtNode()     {}
func (*WhileStmt) stmtNode()  {}
func (*RepeatStmt) stmtNode() {}
func (*ForNumStmt) stmtNode() {}
func (*ForInStmt) stmtNode()  {}
func (*ReturnStmt) stmtNode() {}
func (*BreakStmt) stmtNode()  {}

type NilExpr struct{}
type BoolExpr struct{ Val bool }
type NumExpr struct{ Val float64 }
type StrExpr struct{ Val string }
type VarargExpr struct{}
type IdentExpr struct{ Name string }

type UnaryExpr struct {
	Op   TokKind
	Expr Expr
}

type BinaryExpr struct {
	Op    TokKind
	Left  Expr
	Right Expr
}

type IndexExpr struct {
	Obj Expr
	Key Expr
}

type CallExpr struct {
	Func   Expr
	Method string // non-empty for obj:method(args)
	Args   []Expr
}

type TableField struct {
	Key Expr // nil for sequential array item
	Val Expr
}

type TableExpr struct{ Fields []TableField }

type FuncExpr struct {
	Name   string
	Params []string
	Vararg bool
	Body   []Stmt
}

func (*NilExpr) exprNode()    {}
func (*BoolExpr) exprNode()   {}
func (*NumExpr) exprNode()    {}
func (*StrExpr) exprNode()    {}
func (*VarargExpr) exprNode() {}
func (*IdentExpr) exprNode()  {}
func (*UnaryExpr) exprNode()  {}
func (*BinaryExpr) exprNode() {}
func (*IndexExpr) exprNode()  {}
func (*CallExpr) exprNode()   {}
func (*TableExpr) exprNode()  {}
func (*FuncExpr) exprNode()   {}

// ---- Parser ----

type parser struct {
	toks []Token
	pos  int
}

func Parse(src string) ([]Stmt, error) {
	toks, err := Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	stmts, err := p.parseBlock(TokEOF)
	if err != nil {
		return nil, err
	}
	if p.cur().Kind != TokEOF {
		return nil, fmt.Errorf("line %d: unexpected token %q", p.cur().Line, p.cur().Lit)
	}
	return stmts, nil
}

func (p *parser) cur() Token {
	if p.pos >= len(p.toks) {
		return Token{Kind: TokEOF}
	}
	return p.toks[p.pos]
}

func (p *parser) peek(off int) Token {
	if p.pos+off >= len(p.toks) {
		return Token{Kind: TokEOF}
	}
	return p.toks[p.pos+off]
}

func (p *parser) next() Token {
	t := p.cur()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *parser) expect(k TokKind) (Token, error) {
	t := p.cur()
	if t.Kind != k {
		return t, fmt.Errorf("line %d: unexpected token %q", t.Line, t.Lit)
	}
	p.next()
	return t, nil
}

func isBlockEnd(k TokKind, stop ...TokKind) bool {
	if k == TokEOF {
		return true
	}
	for _, s := range stop {
		if k == s {
			return true
		}
	}
	return false
}

func (p *parser) parseBlock(stop ...TokKind) ([]Stmt, error) {
	var stmts []Stmt
	for !isBlockEnd(p.cur().Kind, stop...) {
		if p.cur().Kind == TokSemi {
			p.next()
			continue
		}
		st, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, st)
		if p.cur().Kind == TokSemi {
			p.next()
		}
	}
	return stmts, nil
}

func (p *parser) parseStmt() (Stmt, error) {
	t := p.cur()
	switch t.Kind {
	case TokLocal:
		return p.parseLocal()
	case TokIf:
		return p.parseIf()
	case TokWhile:
		return p.parseWhile()
	case TokRepeat:
		return p.parseRepeat()
	case TokFor:
		return p.parseFor()
	case TokDo:
		p.next()
		body, err := p.parseBlock(TokEnd)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokEnd); err != nil {
			return nil, err
		}
		return &DoStmt{Body: body}, nil
	case TokFunction:
		return p.parseFuncDecl(false)
	case TokReturn:
		p.next()
		var vals []Expr
		if !isBlockEnd(p.cur().Kind, TokEnd, TokElse, TokElseif, TokUntil, TokSemi) {
			var err error
			vals, err = p.parseExprList()
			if err != nil {
				return nil, err
			}
		}
		return &ReturnStmt{Values: vals}, nil
	case TokBreak:
		p.next()
		return &BreakStmt{}, nil
	default:
		return p.parseExprOrAssignStmt()
	}
}

func (p *parser) parseLocal() (Stmt, error) {
	line := p.next().Line
	if p.cur().Kind == TokFunction {
		return p.parseFuncDecl(true)
	}
	var targets []Expr
	for {
		id, err := p.expect(TokIdent)
		if err != nil {
			return nil, err
		}
		targets = append(targets, &IdentExpr{Name: id.Lit})
		if p.cur().Kind != TokComma {
			break
		}
		p.next()
	}
	var vals []Expr
	if p.cur().Kind == TokAssign {
		p.next()
		var err error
		vals, err = p.parseExprList()
		if err != nil {
			return nil, err
		}
	}
	return &AssignStmt{Targets: targets, Values: vals, IsLocal: true, Line: line}, nil
}

func (p *parser) parseFuncDecl(isLocal bool) (Stmt, error) {
	line := p.next().Line // consume 'function'
	id, err := p.expect(TokIdent)
	if err != nil {
		return nil, err
	}
	var target Expr = &IdentExpr{Name: id.Lit}
	hasMethodSelf := false
	name := id.Lit
	if !isLocal {
		for p.cur().Kind == TokDot {
			p.next()
			fld, err := p.expect(TokIdent)
			if err != nil {
				return nil, err
			}
			target = &IndexExpr{Obj: target, Key: &StrExpr{Val: fld.Lit}}
			name += "." + fld.Lit
		}
		if p.cur().Kind == TokColon {
			p.next()
			fld, err := p.expect(TokIdent)
			if err != nil {
				return nil, err
			}
			target = &IndexExpr{Obj: target, Key: &StrExpr{Val: fld.Lit}}
			name += ":" + fld.Lit
			hasMethodSelf = true
		}
	}
	fn, err := p.parseFuncBody(name, hasMethodSelf)
	if err != nil {
		return nil, err
	}
	return &AssignStmt{Targets: []Expr{target}, Values: []Expr{fn}, IsLocal: isLocal, Line: line}, nil
}

func (p *parser) parseFuncBody(name string, addSelf bool) (*FuncExpr, error) {
	if _, err := p.expect(TokLParen); err != nil {
		return nil, err
	}
	var params []string
	if addSelf {
		params = append(params, "self")
	}
	vararg := false
	if p.cur().Kind != TokRParen {
		for {
			if p.cur().Kind == TokVararg {
				p.next()
				vararg = true
				break
			}
			id, err := p.expect(TokIdent)
			if err != nil {
				return nil, err
			}
			params = append(params, id.Lit)
			if p.cur().Kind != TokComma {
				break
			}
			p.next()
		}
	}
	if _, err := p.expect(TokRParen); err != nil {
		return nil, err
	}
	body, err := p.parseBlock(TokEnd)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokEnd); err != nil {
		return nil, err
	}
	return &FuncExpr{Name: name, Params: params, Vararg: vararg, Body: body}, nil
}

func (p *parser) parseIf() (Stmt, error) {
	p.next() // 'if'
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokThen); err != nil {
		return nil, err
	}
	body, err := p.parseBlock(TokElseif, TokElse, TokEnd)
	if err != nil {
		return nil, err
	}
	st := &IfStmt{Branches: []IfBranch{{Cond: cond, Body: body}}}
	for p.cur().Kind == TokElseif {
		p.next()
		ec, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokThen); err != nil {
			return nil, err
		}
		eb, err := p.parseBlock(TokElseif, TokElse, TokEnd)
		if err != nil {
			return nil, err
		}
		st.Branches = append(st.Branches, IfBranch{Cond: ec, Body: eb})
	}
	if p.cur().Kind == TokElse {
		p.next()
		eb, err := p.parseBlock(TokEnd)
		if err != nil {
			return nil, err
		}
		st.Else = eb
	}
	if _, err := p.expect(TokEnd); err != nil {
		return nil, err
	}
	return st, nil
}

func (p *parser) parseWhile() (Stmt, error) {
	p.next() // 'while'
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokDo); err != nil {
		return nil, err
	}
	body, err := p.parseBlock(TokEnd)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokEnd); err != nil {
		return nil, err
	}
	return &WhileStmt{Cond: cond, Body: body}, nil
}

func (p *parser) parseRepeat() (Stmt, error) {
	p.next() // 'repeat'
	body, err := p.parseBlock(TokUntil)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokUntil); err != nil {
		return nil, err
	}
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return &RepeatStmt{Body: body, Cond: cond}, nil
}

func (p *parser) parseFor() (Stmt, error) {
	p.next() // 'for'
	first, err := p.expect(TokIdent)
	if err != nil {
		return nil, err
	}
	if p.cur().Kind == TokAssign {
		p.next()
		start, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokComma); err != nil {
			return nil, err
		}
		stop, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		var step Expr
		if p.cur().Kind == TokComma {
			p.next()
			step, err = p.parseExpr()
			if err != nil {
				return nil, err
			}
		}
		if _, err := p.expect(TokDo); err != nil {
			return nil, err
		}
		body, err := p.parseBlock(TokEnd)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokEnd); err != nil {
			return nil, err
		}
		return &ForNumStmt{Var: first.Lit, Start: start, Stop: stop, Step: step, Body: body}, nil
	}
	// Generic for-in
	vars := []string{first.Lit}
	for p.cur().Kind == TokComma {
		p.next()
		id, err := p.expect(TokIdent)
		if err != nil {
			return nil, err
		}
		vars = append(vars, id.Lit)
	}
	if _, err := p.expect(TokIn); err != nil {
		return nil, err
	}
	iters, err := p.parseExprList()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokDo); err != nil {
		return nil, err
	}
	body, err := p.parseBlock(TokEnd)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokEnd); err != nil {
		return nil, err
	}
	return &ForInStmt{Vars: vars, Iter: iters, Body: body}, nil
}

func (p *parser) parseExprOrAssignStmt() (Stmt, error) {
	line := p.cur().Line
	first, err := p.parseSuffixedExpr()
	if err != nil {
		return nil, err
	}
	if p.cur().Kind == TokAssign || p.cur().Kind == TokComma {
		targets := []Expr{first}
		for p.cur().Kind == TokComma {
			p.next()
			nxt, err := p.parseSuffixedExpr()
			if err != nil {
				return nil, err
			}
			targets = append(targets, nxt)
		}
		if _, err := p.expect(TokAssign); err != nil {
			return nil, err
		}
		vals, err := p.parseExprList()
		if err != nil {
			return nil, err
		}
		return &AssignStmt{Targets: targets, Values: vals, Line: line}, nil
	}
	if _, ok := first.(*CallExpr); !ok {
		return nil, fmt.Errorf("line %d: syntax error (expected call or assignment)", line)
	}
	return &CallStmt{Call: first, Line: line}, nil
}

func (p *parser) parseExprList() ([]Expr, error) {
	var out []Expr
	for {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		out = append(out, e)
		if p.cur().Kind != TokComma {
			break
		}
		p.next()
	}
	return out, nil
}

func (p *parser) parseExpr() (Expr, error) { return p.parseBinExpr(1) }

func binPrec(k TokKind) (left, right int) {
	switch k {
	case TokOr:
		return 1, 1
	case TokAnd:
		return 2, 2
	case TokLt, TokGt, TokLe, TokGe, TokNeq, TokEq:
		return 3, 3
	case TokPipe:
		return 4, 4
	case TokTilde:
		return 5, 5
	case TokAmp:
		return 6, 6
	case TokLShift, TokRShift:
		return 7, 7
	case TokConcat:
		return 8, 7 // right-associative
	case TokPlus, TokMinus:
		return 9, 9
	case TokStar, TokSlash, TokFloorDiv, TokPercent:
		return 10, 10
	case TokCaret:
		return 12, 11 // right-associative
	default:
		return 0, 0
	}
}

func (p *parser) parseBinExpr(minPrec int) (Expr, error) {
	var lhs Expr
	var err error
	if p.cur().Kind == TokNot || p.cur().Kind == TokMinus || p.cur().Kind == TokHash || p.cur().Kind == TokTilde {
		op := p.next().Kind
		sub, err := p.parseBinExpr(11)
		if err != nil {
			return nil, err
		}
		lhs = &UnaryExpr{Op: op, Expr: sub}
	} else {
		lhs, err = p.parseSimpleExpr()
		if err != nil {
			return nil, err
		}
	}

	for {
		lp, rp := binPrec(p.cur().Kind)
		if lp < minPrec {
			break
		}
		op := p.next().Kind
		rhs, err := p.parseBinExpr(rp + 1)
		if err != nil {
			return nil, err
		}
		lhs = &BinaryExpr{Op: op, Left: lhs, Right: rhs}
	}
	return lhs, nil
}

func (p *parser) parseSimpleExpr() (Expr, error) {
	t := p.cur()
	switch t.Kind {
	case TokNil:
		p.next()
		return &NilExpr{}, nil
	case TokTrue:
		p.next()
		return &BoolExpr{Val: true}, nil
	case TokFalse:
		p.next()
		return &BoolExpr{Val: false}, nil
	case TokNumber:
		p.next()
		return &NumExpr{Val: t.Num}, nil
	case TokString:
		p.next()
		return &StrExpr{Val: t.Lit}, nil
	case TokVararg:
		p.next()
		return &VarargExpr{}, nil
	case TokFunction:
		p.next()
		return p.parseFuncBody("anon", false)
	case TokLBrace:
		return p.parseTable()
	default:
		return p.parseSuffixedExpr()
	}
}

func (p *parser) parseSuffixedExpr() (Expr, error) {
	var e Expr
	t := p.cur()
	switch t.Kind {
	case TokIdent:
		p.next()
		e = &IdentExpr{Name: t.Lit}
	case TokLParen:
		p.next()
		var err error
		e, err = p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokRParen); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("line %d: unexpected token %q in expression", t.Line, t.Lit)
	}

	for {
		switch p.cur().Kind {
		case TokDot:
			p.next()
			fld, err := p.expect(TokIdent)
			if err != nil {
				return nil, err
			}
			e = &IndexExpr{Obj: e, Key: &StrExpr{Val: fld.Lit}}
		case TokLBracket:
			p.next()
			idx, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokRBracket); err != nil {
				return nil, err
			}
			e = &IndexExpr{Obj: e, Key: idx}
		case TokColon:
			p.next()
			m, err := p.expect(TokIdent)
			if err != nil {
				return nil, err
			}
			args, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			e = &CallExpr{Func: e, Method: m.Lit, Args: args}
		case TokLParen, TokString, TokLBrace:
			args, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			e = &CallExpr{Func: e, Args: args}
		default:
			return e, nil
		}
	}
}

func (p *parser) parseCallArgs() ([]Expr, error) {
	switch p.cur().Kind {
	case TokLParen:
		p.next()
		var args []Expr
		if p.cur().Kind != TokRParen {
			var err error
			args, err = p.parseExprList()
			if err != nil {
				return nil, err
			}
		}
		if _, err := p.expect(TokRParen); err != nil {
			return nil, err
		}
		return args, nil
	case TokString:
		t := p.next()
		return []Expr{&StrExpr{Val: t.Lit}}, nil
	case TokLBrace:
		tb, err := p.parseTable()
		if err != nil {
			return nil, err
		}
		return []Expr{tb}, nil
	default:
		return nil, fmt.Errorf("line %d: expected function arguments", p.cur().Line)
	}
}

func (p *parser) parseTable() (*TableExpr, error) {
	p.next() // '{'
	var fields []TableField
	for p.cur().Kind != TokRBrace && p.cur().Kind != TokEOF {
		if p.cur().Kind == TokLBracket {
			p.next()
			k, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokRBracket); err != nil {
				return nil, err
			}
			if _, err := p.expect(TokAssign); err != nil {
				return nil, err
			}
			v, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			fields = append(fields, TableField{Key: k, Val: v})
		} else if p.cur().Kind == TokIdent && p.peek(1).Kind == TokAssign {
			k := p.next()
			p.next() // '='
			v, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			fields = append(fields, TableField{Key: &StrExpr{Val: k.Lit}, Val: v})
		} else {
			v, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			fields = append(fields, TableField{Val: v})
		}
		if p.cur().Kind == TokComma || p.cur().Kind == TokSemi {
			p.next()
		} else {
			break
		}
	}
	if _, err := p.expect(TokRBrace); err != nil {
		return nil, err
	}
	return &TableExpr{Fields: fields}, nil
}
