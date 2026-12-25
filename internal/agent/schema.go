package agent

import (
	"fmt"
	"math"
	"reflect"
	"strings"
)

// validateSchema validates the small JSON-Schema subset used by the tool
// whitelist. It deliberately supports only object schemas with flat scalar /
// array properties: enough for structured tool calls, small enough to audit.
func validateSchema(args map[string]any, schema map[string]any) error {
	if schema == nil {
		return nil
	}
	typ, _ := schema["type"].(string)
	if typ != "" && typ != "object" {
		return fmt.Errorf("%w: root schema must be object", ErrInvalidToolArgs)
	}
	props, _ := schema["properties"].(map[string]any)
	required := stringList(schema["required"])
	for _, key := range required {
		if _, ok := args[key]; !ok {
			return fmt.Errorf("%w: missing required %q", ErrInvalidToolArgs, key)
		}
	}
	if schema["additionalProperties"] == false {
		for key := range args {
			if _, ok := props[key]; !ok {
				return fmt.Errorf("%w: unknown field %q", ErrInvalidToolArgs, key)
			}
		}
	}
	for key, value := range args {
		raw, ok := props[key]
		if !ok {
			continue
		}
		spec, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: invalid schema for %q", ErrInvalidToolArgs, key)
		}
		if err := validateValue(value, spec); err != nil {
			return fmt.Errorf("%w: field %q: %v", ErrInvalidToolArgs, key, err)
		}
	}
	return nil
}

func validateValue(value any, spec map[string]any) error {
	typ, _ := spec["type"].(string)
	switch typ {
	case "", "any":
	case "string":
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("want string")
		}
		if n, ok := intSpec(spec, "minLength"); ok && len(s) < n {
			return fmt.Errorf("length %d < %d", len(s), n)
		}
		if n, ok := intSpec(spec, "maxLength"); ok && len(s) > n {
			return fmt.Errorf("length %d > %d", len(s), n)
		}
	case "number", "integer":
		f, ok := number(value)
		if !ok {
			return fmt.Errorf("want %s", typ)
		}
		if typ == "integer" && math.Trunc(f) != f {
			return fmt.Errorf("want integer")
		}
		if n, ok := number(spec["minimum"]); ok && f < n {
			return fmt.Errorf("value %v < minimum %v", f, n)
		}
		if n, ok := number(spec["maximum"]); ok && f > n {
			return fmt.Errorf("value %v > maximum %v", f, n)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("want boolean")
		}
	case "array":
		arr, ok := value.([]any)
		if !ok {
			return fmt.Errorf("want array")
		}
		if item, ok := spec["items"].(map[string]any); ok {
			for i, v := range arr {
				if err := validateValue(v, item); err != nil {
					return fmt.Errorf("item %d: %v", i, err)
				}
			}
		}
	case "object":
		if _, ok := value.(map[string]any); !ok {
			return fmt.Errorf("want object")
		}
	default:
		return fmt.Errorf("unsupported schema type %q", typ)
	}
	if enum, ok := spec["enum"].([]any); ok && len(enum) > 0 {
		found := false
		for _, item := range enum {
			if reflect.DeepEqual(value, item) || fmt.Sprint(value) == fmt.Sprint(item) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("value %v is not in enum", value)
		}
	}
	return nil
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case uint:
		return float64(n), true
	default:
		return 0, false
	}
}

func intSpec(spec map[string]any, key string) (int, bool) {
	f, ok := number(spec[key])
	return int(f), ok
}

func stringList(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x == "" {
			return nil
		}
		return strings.Split(x, ",")
	default:
		return nil
	}
}
