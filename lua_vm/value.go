// Pure-Go Zero-Trust Lua 5.4 Virtual Machine & Value Model (CGO_ENABLED=0, zero external deps)
// for Binols 7.2.2 WinOLS-compatible scripting sandbox.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package lua_vm

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// ValueKind identifica el tipo dinámico de un valor Lua 5.4.
type ValueKind uint8

const (
	KindNil ValueKind = iota
	KindBool
	KindNumber
	KindString
	KindTable
	KindFunc
)

// GoFunc representa una función nativa de Go expuesta de forma segura al sandbox Lua.
type GoFunc func(vm *VM, args []Value) ([]Value, error)

// Closure representa una función definida en Lua con su entorno léxico capturado.
type Closure struct {
	Name   string
	Params []string
	Vararg bool
	Body   []Stmt
	Env    *Scope
}

// Table implementa una tabla asociativa/array Lua 1-indexed en Go puro.
type Table struct {
	Entries map[string]Value
	Order   []string // preserva orden determinista de inserción para pairs()
}

// NewTable crea una tabla Lua vacía.
func NewTable() *Table {
	return &Table{Entries: make(map[string]Value)}
}

func keyOf(k Value) string {
	switch k.Kind {
	case KindNil:
		return ""
	case KindBool:
		if k.Bool {
			return "b:true"
		}
		return "b:false"
	case KindNumber:
		if k.Num == math.Trunc(k.Num) && !math.IsInf(k.Num, 0) && !math.IsNaN(k.Num) {
			return "n:" + strconv.FormatInt(int64(k.Num), 10)
		}
		return "n:" + strconv.FormatFloat(k.Num, 'g', -1, 64)
	case KindString:
		return "s:" + k.Str
	default:
		return "x:" + k.String()
	}
}

func decodeKey(enc string) Value {
	if strings.HasPrefix(enc, "s:") {
		return StrVal(enc[2:])
	}
	if strings.HasPrefix(enc, "n:") {
		f, _ := strconv.ParseFloat(enc[2:], 64)
		return NumVal(f)
	}
	if enc == "b:true" {
		return BoolVal(true)
	}
	if enc == "b:false" {
		return BoolVal(false)
	}
	return StrVal(enc)
}

// Get obtiene el valor para la clave k (o NilVal si no existe).
func (t *Table) Get(k Value) Value {
	if t == nil || k.Kind == KindNil {
		return NilVal()
	}
	if v, ok := t.Entries[keyOf(k)]; ok {
		return v
	}
	return NilVal()
}

// Set asigna un valor a la clave k (si v es nil, elimina la clave).
func (t *Table) Set(k, v Value) {
	if t == nil || k.Kind == KindNil {
		return
	}
	ek := keyOf(k)
	if v.Kind == KindNil {
		delete(t.Entries, ek)
		return
	}
	if _, exists := t.Entries[ek]; !exists {
		t.Order = append(t.Order, ek)
	}
	t.Entries[ek] = v
}

// ArrayLen devuelve el operador #t de Lua (longitud contigua 1..N).
func (t *Table) ArrayLen() int {
	if t == nil {
		return 0
	}
	n := 0
	for {
		v := t.Get(NumVal(float64(n + 1)))
		if v.Kind == KindNil {
			break
		}
		n++
	}
	return n
}

// KeysSorted devuelve las claves activas en orden determinista.
func (t *Table) KeysSorted() []Value {
	if t == nil {
		return nil
	}
	var out []Value
	seen := make(map[string]bool)
	for _, ek := range t.Order {
		if _, ok := t.Entries[ek]; ok && !seen[ek] {
			seen[ek] = true
			out = append(out, decodeKey(ek))
		}
	}
	return out
}

// Value representa cualquier valor de tiempo de ejecución en Lua 5.4.
type Value struct {
	Kind    ValueKind
	Bool    bool
	Num     float64
	Str     string
	Tbl     *Table
	GoFn    GoFunc
	Closure *Closure
}

func NilVal() Value              { return Value{Kind: KindNil} }
func BoolVal(b bool) Value       { return Value{Kind: KindBool, Bool: b} }
func NumVal(n float64) Value     { return Value{Kind: KindNumber, Num: n} }
func IntVal(n int64) Value       { return Value{Kind: KindNumber, Num: float64(n)} }
func StrVal(s string) Value      { return Value{Kind: KindString, Str: s} }
func TableVal(t *Table) Value    { return Value{Kind: KindTable, Tbl: t} }
func GoFuncVal(fn GoFunc) Value  { return Value{Kind: KindFunc, GoFn: fn} }
func ClosureVal(c *Closure) Value { return Value{Kind: KindFunc, Closure: c} }

// Truthy implementa la semántica Lua: solo nil y false son falsos.
func (v Value) Truthy() bool {
	if v.Kind == KindNil {
		return false
	}
	if v.Kind == KindBool {
		return v.Bool
	}
	return true
}

// TypeName devuelve el nombre de tipo estándar Lua (`type(v)`).
func (v Value) TypeName() string {
	switch v.Kind {
	case KindNil:
		return "nil"
	case KindBool:
		return "boolean"
	case KindNumber:
		return "number"
	case KindString:
		return "string"
	case KindTable:
		return "table"
	case KindFunc:
		return "function"
	default:
		return "nil"
	}
}

// AsNumber intenta convertir a número (número o cadena numérica).
func (v Value) AsNumber() (float64, bool) {
	switch v.Kind {
	case KindNumber:
		return v.Num, true
	case KindString:
		s := strings.TrimSpace(v.Str)
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			if iv, err := strconv.ParseInt(s[2:], 16, 64); err == nil {
				return float64(iv), true
			}
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f, true
		}
		return 0, false
	default:
		return 0, false
	}
}

// AsInt64 convierte un número Lua a int64.
func (v Value) AsInt64() int64 {
	if f, ok := v.AsNumber(); ok {
		return int64(f)
	}
	return 0
}

// String formatea el valor según tostring() de Lua.
func (v Value) String() string {
	switch v.Kind {
	case KindNil:
		return "nil"
	case KindBool:
		if v.Bool {
			return "true"
		}
		return "false"
	case KindNumber:
		if v.Num == math.Trunc(v.Num) && math.Abs(v.Num) < 1e15 && !math.IsInf(v.Num, 0) && !math.IsNaN(v.Num) {
			return strconv.FormatInt(int64(v.Num), 10)
		}
		return strconv.FormatFloat(v.Num, 'g', -1, 64)
	case KindString:
		return v.Str
	case KindTable:
		return fmt.Sprintf("table(%d)", len(v.Tbl.Entries))
	case KindFunc:
		return "function"
	default:
		return "nil"
	}
}

// Equal compara dos valores según el operador == de Lua.
func (v Value) Equal(o Value) bool {
	if v.Kind != o.Kind {
		return false
	}
	switch v.Kind {
	case KindNil:
		return true
	case KindBool:
		return v.Bool == o.Bool
	case KindNumber:
		return v.Num == o.Num
	case KindString:
		return v.Str == o.Str
	case KindTable:
		return v.Tbl == o.Tbl
	case KindFunc:
		return v.Closure != nil && v.Closure == o.Closure
	default:
		return false
	}
}

// TableToGoSlice convierte una tabla array Lua a slice Go ordenado.
func TableToGoSlice(t *Table) []Value {
	n := t.ArrayLen()
	out := make([]Value, n)
	for i := 0; i < n; i++ {
		out[i] = t.Get(NumVal(float64(i + 1)))
	}
	return out
}

// Keep sort imported for table.sort helper in vm.go
var _ = sort.Slice
