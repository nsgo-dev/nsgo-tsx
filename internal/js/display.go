package js

import "fmt"

// Display is how console shows a value: strings as they are, objects as
// JSON where they have one.
func Display(v Value) string {
	if o, ok := v.(*Object); ok {
		if _, isFn := AssertFunction(o); !isFn && o.ClassName() != "Error" {
			if b, err := o.MarshalJSON(); err == nil {
				return string(b)
			}
		}
	}
	return fmt.Sprint(v)
}
