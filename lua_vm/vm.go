// Pure-Go Sandboxed Lua 5.4 Evaluator with context.Context cancellation,
// deterministic instruction step quota, and zero OS/file/process escape surface.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package lua_vm

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	DefaultMaxSteps     = 2_000_000
	DefaultMaxCallDepth = 128
)

var (
	errBreakSignal  = errors.New("break")
	ErrStepQuota    = errors.New("lua sandbox: instruction step quota exceeded")
	ErrCancelled    = errors.New("lua sandbox: execution cancelled")
	ErrMaxCallDepth = errors.New("lua sandbox: stack overflow (max call depth)")
)

type returnSignal struct{ values []Value }

func (r returnSignal) Error() string { return "return" }

// Scope implementa el alcance léxico de variables locales y globales.
type Scope struct {
	parent *Scope
	vars   map[string]Value
	vararg []Value
}

func newScope(parent *Scope) *Scope {
	return &Scope{parent: parent, vars: make(map[string]Value)}
}

func (s *Scope) Get(name string) Value {
	for cur := s; cur != nil; cur = cur.parent {
		if v, ok := cur.vars[name]; ok {
			return v
		}
	}
	return NilVal()
}

func (s *Scope) SetLocal(name string, v Value) {
	s.vars[name] = v
}

func (s *Scope) Assign(name string, v Value) {
	for cur := s; cur != nil; cur = cur.parent {
		if _, ok := cur.vars[name]; ok {
			cur.vars[name] = v
			return
		}
		if cur.parent == nil {
			cur.vars[name] = v
			return
		}
	}
}

// VM ejecuta scripts Lua 5.4 dentro de un sandbox completamente aislado.
type VM struct {
	ctx          context.Context
	globals      *Scope
	Steps        int
	MaxSteps     int
	CallDepth    int
	MaxCallDepth int
	Output       []string
	OnPrint      func(line string)
}

// NewVM crea una nueva instancia aislada de Lua 5.4 con bibliotecas estándar seguras (sin os/io/package).
func NewVM(ctx context.Context) *VM {
	if ctx == nil {
		ctx = context.Background()
	}
	vm := &VM{
		ctx:          ctx,
		globals:      newScope(nil),
		MaxSteps:     DefaultMaxSteps,
		MaxCallDepth: DefaultMaxCallDepth,
	}
	vm.installSafeStdlib()
	return vm
}

// SetGlobal registra una constante, tabla o función Go en el entorno global del sandbox.
func (vm *VM) SetGlobal(name string, v Value) {
	vm.globals.SetLocal(name, v)
}

// GetGlobal consulta una variable global del sandbox tras la ejecución.
func (vm *VM) GetGlobal(name string) Value {
	return vm.globals.Get(name)
}

// Ctx devuelve el contexto de cancelación activo de la VM.
func (vm *VM) Ctx() context.Context {
	if vm == nil || vm.ctx == nil {
		return context.Background()
	}
	return vm.ctx
}

// RegisterFunc registra una función Go nativa en el espacio global Lua.
func (vm *VM) RegisterFunc(name string, fn GoFunc) {
	vm.globals.SetLocal(name, GoFuncVal(fn))
}

// RunString parsea y ejecuta código fuente Lua 5.4 respetando cancelación y cuota de pasos.
func (vm *VM) RunString(src string) ([]Value, error) {
	stmts, err := Parse(src)
	if err != nil {
		return nil, err
	}
	err = vm.execBlock(stmts, vm.globals)
	if err != nil {
		if rs, ok := err.(returnSignal); ok {
			return rs.values, nil
		}
		return nil, err
	}
	return nil, nil
}

func (vm *VM) tick() error {
	vm.Steps++
	if vm.MaxSteps > 0 && vm.Steps > vm.MaxSteps {
		return ErrStepQuota
	}
	if vm.ctx != nil && (vm.Steps&15 == 0 || vm.Steps <= 32) {
		if vm.ctx.Err() != nil {
			return ErrCancelled
		}
	}
	return nil
}

func (vm *VM) execBlock(stmts []Stmt, sc *Scope) error {
	for _, st := range stmts {
		if err := vm.tick(); err != nil {
			return err
		}
		if err := vm.execStmt(st, sc); err != nil {
			return err
		}
	}
	return nil
}

func (vm *VM) execStmt(st Stmt, sc *Scope) error {
	switch s := st.(type) {
	case *AssignStmt:
		vals, err := vm.evalExprList(s.Values, sc)
		if err != nil {
			return err
		}
		for i, tgt := range s.Targets {
			v := NilVal()
			if i < len(vals) {
				v = vals[i]
			}
			switch t := tgt.(type) {
			case *IdentExpr:
				if s.IsLocal {
					sc.SetLocal(t.Name, v)
				} else {
					sc.Assign(t.Name, v)
				}
			case *IndexExpr:
				obj, err := vm.evalOne(t.Obj, sc)
				if err != nil {
					return err
				}
				key, err := vm.evalOne(t.Key, sc)
				if err != nil {
					return err
				}
				if obj.Kind != KindTable || obj.Tbl == nil {
					return fmt.Errorf("attempt to index a %s value", obj.TypeName())
				}
				obj.Tbl.Set(key, v)
			default:
				return fmt.Errorf("invalid assignment target")
			}
		}
		return nil

	case *CallStmt:
		_, err := vm.evalExpr(s.Call, sc)
		return err

	case *DoStmt:
		return vm.execBlock(s.Body, newScope(sc))

	case *IfStmt:
		for _, br := range s.Branches {
			c, err := vm.evalOne(br.Cond, sc)
			if err != nil {
				return err
			}
			if c.Truthy() {
				return vm.execBlock(br.Body, newScope(sc))
			}
		}
		if len(s.Else) > 0 {
			return vm.execBlock(s.Else, newScope(sc))
		}
		return nil

	case *WhileStmt:
		for {
			if err := vm.tick(); err != nil {
				return err
			}
			c, err := vm.evalOne(s.Cond, sc)
			if err != nil {
				return err
			}
			if !c.Truthy() {
				break
			}
			if err := vm.execBlock(s.Body, newScope(sc)); err != nil {
				if errors.Is(err, errBreakSignal) {
					break
				}
				return err
			}
		}
		return nil

	case *RepeatStmt:
		for {
			if err := vm.tick(); err != nil {
				return err
			}
			loopSc := newScope(sc)
			if err := vm.execBlock(s.Body, loopSc); err != nil {
				if errors.Is(err, errBreakSignal) {
					break
				}
				return err
			}
			c, err := vm.evalOne(s.Cond, loopSc)
			if err != nil {
				return err
			}
			if c.Truthy() {
				break
			}
		}
		return nil

	case *ForNumStmt:
		vStart, err := vm.evalOne(s.Start, sc)
		if err != nil {
			return err
		}
		vStop, err := vm.evalOne(s.Stop, sc)
		if err != nil {
			return err
		}
		start, ok1 := vStart.AsNumber()
		stop, ok2 := vStop.AsNumber()
		if !ok1 || !ok2 {
			return fmt.Errorf("'for' limit must be a number")
		}
		step := 1.0
		if s.Step != nil {
			vStep, err := vm.evalOne(s.Step, sc)
			if err != nil {
				return err
			}
			var ok3 bool
			step, ok3 = vStep.AsNumber()
			if !ok3 || step == 0 {
				return fmt.Errorf("'for' step must be a non-zero number")
			}
		}
		for cur := start; (step > 0 && cur <= stop) || (step < 0 && cur >= stop); cur += step {
			if err := vm.tick(); err != nil {
				return err
			}
			loopSc := newScope(sc)
			loopSc.SetLocal(s.Var, NumVal(cur))
			if err := vm.execBlock(s.Body, loopSc); err != nil {
				if errors.Is(err, errBreakSignal) {
					break
				}
				return err
			}
		}
		return nil

	case *ForInStmt:
		iters, err := vm.evalExprList(s.Iter, sc)
		if err != nil {
			return err
		}
		if len(iters) == 0 || iters[0].Kind != KindFunc {
			return fmt.Errorf("for-in iterator must be a function")
		}
		iterFn := iters[0]
		state := NilVal()
		ctrl := NilVal()
		if len(iters) > 1 {
			state = iters[1]
		}
		if len(iters) > 2 {
			ctrl = iters[2]
		}
		for {
			if err := vm.tick(); err != nil {
				return err
			}
			res, err := vm.callValue(iterFn, []Value{state, ctrl})
			if err != nil {
				return err
			}
			if len(res) == 0 || res[0].Kind == KindNil {
				break
			}
			ctrl = res[0]
			loopSc := newScope(sc)
			for i, vn := range s.Vars {
				if i < len(res) {
					loopSc.SetLocal(vn, res[i])
				} else {
					loopSc.SetLocal(vn, NilVal())
				}
			}
			if err := vm.execBlock(s.Body, loopSc); err != nil {
				if errors.Is(err, errBreakSignal) {
					break
				}
				return err
			}
		}
		return nil

	case *ReturnStmt:
		vals, err := vm.evalExprList(s.Values, sc)
		if err != nil {
			return err
		}
		return returnSignal{values: vals}

	case *BreakStmt:
		return errBreakSignal
	}
	return nil
}

func (vm *VM) evalExprList(exprs []Expr, sc *Scope) ([]Value, error) {
	if len(exprs) == 0 {
		return nil, nil
	}
	var out []Value
	for i, e := range exprs {
		vals, err := vm.evalExpr(e, sc)
		if err != nil {
			return nil, err
		}
		if i == len(exprs)-1 {
			if len(vals) == 0 {
				out = append(out, NilVal())
			} else {
				out = append(out, vals...)
			}
		} else {
			if len(vals) == 0 {
				out = append(out, NilVal())
			} else {
				out = append(out, vals[0])
			}
		}
	}
	return out, nil
}

func (vm *VM) evalOne(e Expr, sc *Scope) (Value, error) {
	vals, err := vm.evalExpr(e, sc)
	if err != nil {
		return NilVal(), err
	}
	if len(vals) == 0 {
		return NilVal(), nil
	}
	return vals[0], nil
}

func (vm *VM) evalExpr(e Expr, sc *Scope) ([]Value, error) {
	switch ex := e.(type) {
	case *NilExpr:
		return []Value{NilVal()}, nil
	case *BoolExpr:
		return []Value{BoolVal(ex.Val)}, nil
	case *NumExpr:
		return []Value{NumVal(ex.Val)}, nil
	case *StrExpr:
		return []Value{StrVal(ex.Val)}, nil
	case *VarargExpr:
		for cur := sc; cur != nil; cur = cur.parent {
			if cur.vararg != nil {
				return cur.vararg, nil
			}
		}
		return nil, nil
	case *IdentExpr:
		return []Value{sc.Get(ex.Name)}, nil
	case *FuncExpr:
		return []Value{ClosureVal(&Closure{
			Name:   ex.Name,
			Params: ex.Params,
			Vararg: ex.Vararg,
			Body:   ex.Body,
			Env:    sc,
		})}, nil
	case *TableExpr:
		tbl := NewTable()
		arrIdx := 1
		for i, f := range ex.Fields {
			if f.Key == nil {
				if i == len(ex.Fields)-1 {
					vs, err := vm.evalExpr(f.Val, sc)
					if err != nil {
						return nil, err
					}
					for _, v := range vs {
						tbl.Set(NumVal(float64(arrIdx)), v)
						arrIdx++
					}
				} else {
					v, err := vm.evalOne(f.Val, sc)
					if err != nil {
						return nil, err
					}
					tbl.Set(NumVal(float64(arrIdx)), v)
					arrIdx++
				}
			} else {
				k, err := vm.evalOne(f.Key, sc)
				if err != nil {
					return nil, err
				}
				v, err := vm.evalOne(f.Val, sc)
				if err != nil {
					return nil, err
				}
				tbl.Set(k, v)
			}
		}
		return []Value{TableVal(tbl)}, nil

	case *IndexExpr:
		obj, err := vm.evalOne(ex.Obj, sc)
		if err != nil {
			return nil, err
		}
		key, err := vm.evalOne(ex.Key, sc)
		if err != nil {
			return nil, err
		}
		if obj.Kind == KindTable && obj.Tbl != nil {
			return []Value{obj.Tbl.Get(key)}, nil
		}
		if obj.Kind == KindString && key.Kind == KindString {
			// Soporte para s:upper(), s:sub(...), etc.
			if stbl := vm.globals.Get("string"); stbl.Kind == KindTable && stbl.Tbl != nil {
				return []Value{stbl.Tbl.Get(key)}, nil
			}
		}
		return nil, fmt.Errorf("attempt to index a %s value", obj.TypeName())

	case *UnaryExpr:
		v, err := vm.evalOne(ex.Expr, sc)
		if err != nil {
			return nil, err
		}
		switch ex.Op {
		case TokNot:
			return []Value{BoolVal(!v.Truthy())}, nil
		case TokMinus:
			f, ok := v.AsNumber()
			if !ok {
				return nil, fmt.Errorf("attempt to negate a %s value", v.TypeName())
			}
			return []Value{NumVal(-f)}, nil
		case TokTilde:
			f, ok := v.AsNumber()
			if !ok {
				return nil, fmt.Errorf("attempt bitwise NOT on %s", v.TypeName())
			}
			return []Value{IntVal(^int64(f))}, nil
		case TokHash:
			if v.Kind == KindString {
				return []Value{NumVal(float64(len(v.Str)))}, nil
			}
			if v.Kind == KindTable && v.Tbl != nil {
				return []Value{NumVal(float64(v.Tbl.ArrayLen()))}, nil
			}
			return nil, fmt.Errorf("attempt to get length of a %s value", v.TypeName())
		}

	case *BinaryExpr:
		// Cortocircuito and/or
		if ex.Op == TokAnd {
			l, err := vm.evalOne(ex.Left, sc)
			if err != nil {
				return nil, err
			}
			if !l.Truthy() {
				return []Value{l}, nil
			}
			r, err := vm.evalOne(ex.Right, sc)
			if err != nil {
				return nil, err
			}
			return []Value{r}, nil
		}
		if ex.Op == TokOr {
			l, err := vm.evalOne(ex.Left, sc)
			if err != nil {
				return nil, err
			}
			if l.Truthy() {
				return []Value{l}, nil
			}
			r, err := vm.evalOne(ex.Right, sc)
			if err != nil {
				return nil, err
			}
			return []Value{r}, nil
		}
		l, err := vm.evalOne(ex.Left, sc)
		if err != nil {
			return nil, err
		}
		r, err := vm.evalOne(ex.Right, sc)
		if err != nil {
			return nil, err
		}
		res, err := evalBinaryOp(ex.Op, l, r)
		if err != nil {
			return nil, err
		}
		return []Value{res}, nil

	case *CallExpr:
		if ex.Method != "" {
			recv, err := vm.evalOne(ex.Func, sc)
			if err != nil {
				return nil, err
			}
			var fn Value
			if recv.Kind == KindTable && recv.Tbl != nil {
				fn = recv.Tbl.Get(StrVal(ex.Method))
			} else if recv.Kind == KindString {
				if stbl := vm.globals.Get("string"); stbl.Kind == KindTable && stbl.Tbl != nil {
					fn = stbl.Tbl.Get(StrVal(ex.Method))
				}
			}
			args, err := vm.evalExprList(ex.Args, sc)
			if err != nil {
				return nil, err
			}
			callArgs := append([]Value{recv}, args...)
			return vm.callValue(fn, callArgs)
		}
		fn, err := vm.evalOne(ex.Func, sc)
		if err != nil {
			return nil, err
		}
		args, err := vm.evalExprList(ex.Args, sc)
		if err != nil {
			return nil, err
		}
		return vm.callValue(fn, args)
	}
	return []Value{NilVal()}, nil
}

func (vm *VM) callValue(fn Value, args []Value) ([]Value, error) {
	if fn.Kind != KindFunc {
		return nil, fmt.Errorf("attempt to call a %s value", fn.TypeName())
	}
	vm.CallDepth++
	if vm.CallDepth > vm.MaxCallDepth {
		vm.CallDepth--
		return nil, ErrMaxCallDepth
	}
	defer func() { vm.CallDepth-- }()

	if fn.GoFn != nil {
		return fn.GoFn(vm, args)
	}
	cl := fn.Closure
	if cl == nil {
		return nil, fmt.Errorf("nil closure")
	}
	callSc := newScope(cl.Env)
	for i, pname := range cl.Params {
		if i < len(args) {
			callSc.SetLocal(pname, args[i])
		} else {
			callSc.SetLocal(pname, NilVal())
		}
	}
	if cl.Vararg {
		if len(args) > len(cl.Params) {
			callSc.vararg = args[len(cl.Params):]
		} else {
			callSc.vararg = []Value{}
		}
	}
	err := vm.execBlock(cl.Body, callSc)
	if err != nil {
		if rs, ok := err.(returnSignal); ok {
			return rs.values, nil
		}
		return nil, err
	}
	return nil, nil
}

func evalBinaryOp(op TokKind, l, r Value) (Value, error) {
	switch op {
	case TokEq:
		return BoolVal(l.Equal(r)), nil
	case TokNeq:
		return BoolVal(!l.Equal(r)), nil
	case TokConcat:
		return StrVal(l.String() + r.String()), nil
	case TokLt, TokLe, TokGt, TokGe:
		if l.Kind == KindString && r.Kind == KindString {
			switch op {
			case TokLt:
				return BoolVal(l.Str < r.Str), nil
			case TokLe:
				return BoolVal(l.Str <= r.Str), nil
			case TokGt:
				return BoolVal(l.Str > r.Str), nil
			case TokGe:
				return BoolVal(l.Str >= r.Str), nil
			}
		}
		a, ok1 := l.AsNumber()
		b, ok2 := r.AsNumber()
		if !ok1 || !ok2 {
			return NilVal(), fmt.Errorf("attempt to compare %s with %s", l.TypeName(), r.TypeName())
		}
		switch op {
		case TokLt:
			return BoolVal(a < b), nil
		case TokLe:
			return BoolVal(a <= b), nil
		case TokGt:
			return BoolVal(a > b), nil
		case TokGe:
			return BoolVal(a >= b), nil
		}
	}

	a, ok1 := l.AsNumber()
	b, ok2 := r.AsNumber()
	if !ok1 || !ok2 {
		return NilVal(), fmt.Errorf("attempt arithmetic on %s and %s", l.TypeName(), r.TypeName())
	}
	switch op {
	case TokPlus:
		return NumVal(a + b), nil
	case TokMinus:
		return NumVal(a - b), nil
	case TokStar:
		return NumVal(a * b), nil
	case TokSlash:
		return NumVal(a / b), nil
	case TokFloorDiv:
		if b == 0 {
			return NilVal(), fmt.Errorf("integer division by zero")
		}
		return NumVal(math.Floor(a / b)), nil
	case TokPercent:
		if b == 0 {
			return NilVal(), fmt.Errorf("modulo by zero")
		}
		return NumVal(a - math.Floor(a/b)*b), nil
	case TokCaret:
		return NumVal(math.Pow(a, b)), nil
	case TokAmp:
		return IntVal(int64(a) & int64(b)), nil
	case TokPipe:
		return IntVal(int64(a) | int64(b)), nil
	case TokTilde:
		return IntVal(int64(a) ^ int64(b)), nil
	case TokLShift:
		return IntVal(int64(a) << uint(b)), nil
	case TokRShift:
		return IntVal(int64(uint64(int64(a)) >> uint(b))), nil
	}
	return NilVal(), fmt.Errorf("unsupported binary operator")
}

func (vm *VM) installSafeStdlib() {
	vm.SetGlobal("_VERSION", StrVal("Lua 5.4 (Binols Pure-Go Sandbox)"))

	vm.RegisterFunc("print", func(vm *VM, args []Value) ([]Value, error) {
		parts := make([]string, len(args))
		for i, a := range args {
			parts[i] = a.String()
		}
		line := strings.Join(parts, "\t")
		vm.Output = append(vm.Output, line)
		if vm.OnPrint != nil {
			vm.OnPrint(line)
		}
		return nil, nil
	})
	vm.RegisterFunc("tostring", func(_ *VM, args []Value) ([]Value, error) {
		if len(args) == 0 {
			return []Value{StrVal("")}, nil
		}
		return []Value{StrVal(args[0].String())}, nil
	})
	vm.RegisterFunc("tonumber", func(_ *VM, args []Value) ([]Value, error) {
		if len(args) == 0 {
			return []Value{NilVal()}, nil
		}
		if len(args) >= 2 {
			base := int(args[1].AsInt64())
			if base >= 2 && base <= 36 {
				if iv, err := strconv.ParseInt(strings.TrimSpace(args[0].String()), base, 64); err == nil {
					return []Value{IntVal(iv)}, nil
				}
				return []Value{NilVal()}, nil
			}
		}
		if f, ok := args[0].AsNumber(); ok {
			return []Value{NumVal(f)}, nil
		}
		return []Value{NilVal()}, nil
	})
	vm.RegisterFunc("type", func(_ *VM, args []Value) ([]Value, error) {
		if len(args) == 0 {
			return []Value{StrVal("nil")}, nil
		}
		return []Value{StrVal(args[0].TypeName())}, nil
	})
	vm.RegisterFunc("assert", func(_ *VM, args []Value) ([]Value, error) {
		if len(args) == 0 || !args[0].Truthy() {
			msg := "assertion failed!"
			if len(args) > 1 {
				msg = args[1].String()
			}
			return nil, errors.New(msg)
		}
		return args, nil
	})
	vm.RegisterFunc("error", func(_ *VM, args []Value) ([]Value, error) {
		msg := "lua error"
		if len(args) > 0 {
			msg = args[0].String()
		}
		return nil, errors.New(msg)
	})
	vm.RegisterFunc("pcall", func(vm *VM, args []Value) ([]Value, error) {
		if len(args) == 0 {
			return []Value{BoolVal(false), StrVal("missing function")}, nil
		}
		res, err := vm.callValue(args[0], args[1:])
		if err != nil {
			if errors.Is(err, ErrStepQuota) || errors.Is(err, ErrCancelled) {
				return nil, err // never swallow sandbox termination signals!
			}
			return []Value{BoolVal(false), StrVal(err.Error())}, nil
		}
		return append([]Value{BoolVal(true)}, res...), nil
	})
	vm.RegisterFunc("ipairs", func(_ *VM, args []Value) ([]Value, error) {
		if len(args) == 0 || args[0].Kind != KindTable {
			return nil, fmt.Errorf("ipairs expects a table")
		}
		tbl := args[0]
		iter := GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
			idx := int(a[1].AsInt64()) + 1
			v := tbl.Tbl.Get(NumVal(float64(idx)))
			if v.Kind == KindNil {
				return []Value{NilVal()}, nil
			}
			return []Value{NumVal(float64(idx)), v}, nil
		})
		return []Value{iter, tbl, NumVal(0)}, nil
	})
	vm.RegisterFunc("pairs", func(_ *VM, args []Value) ([]Value, error) {
		if len(args) == 0 || args[0].Kind != KindTable {
			return nil, fmt.Errorf("pairs expects a table")
		}
		tbl := args[0].Tbl
		keys := tbl.KeysSorted()
		pos := 0
		iter := GoFuncVal(func(_ *VM, _ []Value) ([]Value, error) {
			for pos < len(keys) {
				k := keys[pos]
				pos++
				v := tbl.Get(k)
				if v.Kind != KindNil {
					return []Value{k, v}, nil
				}
			}
			return []Value{NilVal()}, nil
		})
		return []Value{iter, args[0], NilVal()}, nil
	})

	// math.*
	mt := NewTable()
	mt.Set(StrVal("pi"), NumVal(math.Pi))
	mt.Set(StrVal("huge"), NumVal(math.Inf(1)))
	mt.Set(StrVal("abs"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { v, _ := a[0].AsNumber(); return []Value{NumVal(math.Abs(v))}, nil }))
	mt.Set(StrVal("floor"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { v, _ := a[0].AsNumber(); return []Value{NumVal(math.Floor(v))}, nil }))
	mt.Set(StrVal("ceil"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { v, _ := a[0].AsNumber(); return []Value{NumVal(math.Ceil(v))}, nil }))
	mt.Set(StrVal("sqrt"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { v, _ := a[0].AsNumber(); return []Value{NumVal(math.Sqrt(v))}, nil }))
	mt.Set(StrVal("sin"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { v, _ := a[0].AsNumber(); return []Value{NumVal(math.Sin(v))}, nil }))
	mt.Set(StrVal("cos"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { v, _ := a[0].AsNumber(); return []Value{NumVal(math.Cos(v))}, nil }))
	mt.Set(StrVal("min"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		if len(a) == 0 {
			return []Value{NilVal()}, nil
		}
		m, _ := a[0].AsNumber()
		for _, x := range a[1:] {
			v, _ := x.AsNumber()
			if v < m {
				m = v
			}
		}
		return []Value{NumVal(m)}, nil
	}))
	mt.Set(StrVal("max"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		if len(a) == 0 {
			return []Value{NilVal()}, nil
		}
		m, _ := a[0].AsNumber()
		for _, x := range a[1:] {
			v, _ := x.AsNumber()
			if v > m {
				m = v
			}
		}
		return []Value{NumVal(m)}, nil
	}))
	vm.SetGlobal("math", TableVal(mt))

	// string.*
	st := NewTable()
	st.Set(StrVal("len"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { return []Value{NumVal(float64(len(a[0].String())))}, nil }))
	st.Set(StrVal("upper"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { return []Value{StrVal(strings.ToUpper(a[0].String()))}, nil }))
	st.Set(StrVal("lower"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) { return []Value{StrVal(strings.ToLower(a[0].String()))}, nil }))
	st.Set(StrVal("sub"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		s := a[0].String()
		n := len(s)
		i := int(a[1].AsInt64())
		j := n
		if len(a) >= 3 {
			j = int(a[2].AsInt64())
		}
		if i < 0 {
			i = n + i + 1
		}
		if j < 0 {
			j = n + j + 1
		}
		if i < 1 {
			i = 1
		}
		if j > n {
			j = n
		}
		if i > j || n == 0 {
			return []Value{StrVal("")}, nil
		}
		return []Value{StrVal(s[i-1 : j])}, nil
	}))
	st.Set(StrVal("format"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		if len(a) == 0 {
			return []Value{StrVal("")}, nil
		}
		fmtStr := a[0].String()
		goArgs := make([]any, 0, len(a)-1)
		for _, x := range a[1:] {
			switch x.Kind {
			case KindNumber:
				if x.Num == math.Trunc(x.Num) && (strings.Contains(fmtStr, "%d") || strings.Contains(fmtStr, "%X") || strings.Contains(fmtStr, "%x") || strings.Contains(fmtStr, "%0")) {
					goArgs = append(goArgs, int64(x.Num))
				} else {
					goArgs = append(goArgs, x.Num)
				}
			default:
				goArgs = append(goArgs, x.String())
			}
		}
		return []Value{StrVal(fmt.Sprintf(fmtStr, goArgs...))}, nil
	}))
	st.Set(StrVal("find"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		if len(a) < 2 {
			return []Value{NilVal()}, nil
		}
		idx := strings.Index(a[0].String(), a[1].String())
		if idx < 0 {
			return []Value{NilVal()}, nil
		}
		return []Value{NumVal(float64(idx + 1)), NumVal(float64(idx + len(a[1].String())))}, nil
	}))
	vm.SetGlobal("string", TableVal(st))

	// table.*
	tt := NewTable()
	tt.Set(StrVal("insert"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		if len(a) < 2 || a[0].Kind != KindTable {
			return nil, fmt.Errorf("table.insert expects table and value")
		}
		t := a[0].Tbl
		n := t.ArrayLen()
		t.Set(NumVal(float64(n+1)), a[len(a)-1])
		return nil, nil
	}))
	tt.Set(StrVal("concat"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		if len(a) == 0 || a[0].Kind != KindTable {
			return []Value{StrVal("")}, nil
		}
		sep := ""
		if len(a) > 1 {
			sep = a[1].String()
		}
		sl := TableToGoSlice(a[0].Tbl)
		parts := make([]string, len(sl))
		for i, v := range sl {
			parts[i] = v.String()
		}
		return []Value{StrVal(strings.Join(parts, sep))}, nil
	}))
	tt.Set(StrVal("sort"), GoFuncVal(func(_ *VM, a []Value) ([]Value, error) {
		if len(a) == 0 || a[0].Kind != KindTable {
			return nil, nil
		}
		t := a[0].Tbl
		sl := TableToGoSlice(t)
		sort.SliceStable(sl, func(i, j int) bool {
			if sl[i].Kind == KindNumber && sl[j].Kind == KindNumber {
				return sl[i].Num < sl[j].Num
			}
			return sl[i].String() < sl[j].String()
		})
		for i, v := range sl {
			t.Set(NumVal(float64(i+1)), v)
		}
		return nil, nil
	}))
	vm.SetGlobal("table", TableVal(tt))
}
