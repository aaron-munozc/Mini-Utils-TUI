package tree

import (
	"encoding/json"
	"fmt"
)

// Count can be a number, the word "auto", or absent.
type Count struct {
	Auto   bool
	Number int
	Set    bool // true if provided (not omitted)
}

func (c *Count) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*c = Count{Auto: true, Set: false}
		return nil
	}

	var num int
	if err := json.Unmarshal(data, &num); err == nil {
		*c = Count{Number: num, Set: true}
		return nil
	}

	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		if s == "auto" {
			*c = Count{Auto: true, Set: true}
			return nil
		}
		return fmt.Errorf("invalid string value for Count: %q", s)
	}

	return fmt.Errorf("invalid type for Count: %s", string(data))
}

func (c *Count) MarshalJSON() ([]byte, error) {
	if !c.Set {
		return []byte("null"), nil
	}
	if c.Auto {
		return json.Marshal("auto")
	}
	return json.Marshal(c.Number)
}
