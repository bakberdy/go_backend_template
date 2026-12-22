package toggle

import (
	"bytes"
	"encoding/json"
)

// Type is the type of the values of a toggle.
type Type string

const (
	TypeBool   Type = "bool"
	TypeInt    Type = "int"
	TypeString Type = "string"
)

// Value is what a toggle gives to an app: true or false, a whole number or a
// text. The zero Value is none of them.
type Value struct{ content any }

func ValueOf[T bool | int64 | string](content T) Value { return Value{content} }

// Type returns nothing for the zero Value.
func (v Value) Type() Type {
	switch v.content.(type) {
	case bool:
		return TypeBool
	case int64:
		return TypeInt
	case string:
		return TypeString
	}
	return ""
}

func (v Value) MarshalJSON() ([]byte, error) { return json.Marshal(v.content) }

// UnmarshalJSON reads what no toggle can have as the zero Value, so that the
// check of the toggle can name the field. A number such as 10.5 is one of these
// cases: it is never rounded.
func (v *Value) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var content any
	if err := decoder.Decode(&content); err != nil {
		return err
	}
	*v = Value{}
	switch content := content.(type) {
	case bool, string:
		v.content = content
	case json.Number:
		if whole, err := content.Int64(); err == nil {
			v.content = whole
		}
	}
	return nil
}
