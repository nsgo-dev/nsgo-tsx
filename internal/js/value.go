// Package js defines the JavaScript API TSX shares between moejs and the browser.
package js

import "reflect"

// Value is a JavaScript primitive or object. A nil Value denotes a missing
// property, distinct from the JavaScript values null and undefined.
type Value interface {
	Export() any
	ExportType() reflect.Type
	ToInteger() int64
	ToFloat() float64
	ToNumber() Value
	ToString() Value
	ToBoolean() bool
	String() string
	StrictEquals(Value) bool
}

// objectAPI is the object method set both engines expose.
type objectAPI interface {
	Value
	Get(string) Value
	Index(int) Value
	Length() int
	Items() []Value
	Set(string, any) error
	Keys() []string
	GetSymbol(*Symbol) Value
	SetSymbol(*Symbol, any) error
	DefineDataProperty(string, Value, Flag, Flag, Flag) error
	DefineDataPropertySymbol(*Symbol, Value, Flag, Flag, Flag) error
	DefineAccessorProperty(string, Value, Value, Flag, Flag) error
	Prototype() *Object
	SetPrototype(*Object) error
	ClassName() string
	MarshalJSON() ([]byte, error)
}

var (
	_ objectAPI = (*Object)(nil)
	_ Value     = (*Symbol)(nil)
)

// Callable is a JS function as Go calls it.
type Callable func(this Value, args ...Value) (Value, error)

// Constructor is a JS constructor as Go calls it with new.
type Constructor func(newTarget *Object, args ...Value) (*Object, error)

// Flag is a property attribute's setting.
type Flag int

const (
	FLAG_NOT_SET Flag = iota
	FLAG_FALSE
	FLAG_TRUE
)

// FunctionCall is a call of a Go function from JS.
type FunctionCall struct {
	This      Value
	Arguments []Value
}

// Argument returns argument i, undefined when missing.
func (f FunctionCall) Argument(i int) Value {
	if i < len(f.Arguments) {
		return f.Arguments[i]
	}
	return Undefined()
}

// ConstructorCall is a call of a Go constructor with new.
type ConstructorCall struct {
	This      *Object
	Arguments []Value
	NewTarget *Object
}

// Argument returns argument i, undefined when missing.
func (f ConstructorCall) Argument(i int) Value {
	if i < len(f.Arguments) {
		return f.Arguments[i]
	}
	return Undefined()
}

// PromiseState is a promise's state.
type PromiseState int

const (
	PromiseStatePending PromiseState = iota
	PromiseStateFulfilled
	PromiseStateRejected
)

// maxHoles is how many elements an array may lack among those one conversion takes: a length costs JavaScript nothing, while Go's slice has room for each element.
const maxHoles = 1 << 20

const (
	tooManyHoles = "an array lacks too many of its elements to convert"
	tooLarge     = "the values to convert are larger than the memory limit"
)

// conversion counts what one conversion of JavaScript's values to Go takes, nested values included, so that neither a length nor a value held many times makes Go allocate far more than the values hold.
type conversion struct {
	depth, holes int
	bytes, limit int64
}

// begin starts a conversion, held to limit bytes unless it is zero, or goes on with the one under way.
func (c *conversion) begin(limit int64) {
	if c.depth == 0 {
		*c = conversion{limit: limit}
	}
	c.depth++
}

func (c *conversion) end() { c.depth-- }

// skip counts n elements an array lacks, returning why it is refused.
func (c *conversion) skip(n int) string {
	if n > maxHoles-c.holes {
		return tooManyHoles
	}
	c.holes += n
	return ""
}

// take counts n bytes of a conversion under way, returning why they are refused.
func (c *conversion) take(n int64) string {
	if c.depth == 0 {
		return ""
	}
	if c.limit > 0 && n > c.limit-c.bytes {
		return tooLarge
	}
	c.bytes += n
	return ""
}
