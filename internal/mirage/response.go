package mirage

import (
	"encoding/json"
	"fmt"
)

// Cactus can serialize non-finite confidence scores as bare -nan/inf tokens.
// JSON has no representation for these numbers: use null to mean unavailable,
// without changing recognized text or inventing a numeric confidence value.
func normalizeResponse(raw []byte) ([]byte, error) {
	if json.Valid(raw) {
		return raw, nil
	}
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		start := i
		switch {
		case raw[i] == '"':
			// Copy strings verbatim, including escapes and words like "nan".
			i++
			for i < len(raw) {
				c := raw[i]
				i++
				if c == '\\' && i < len(raw) {
					i++
				} else if c == '"' {
					break
				}
			}
		case jsonDelimiter(raw[i]):
			i++
		default:
			for i < len(raw) && raw[i] != '"' && !jsonDelimiter(raw[i]) {
				i++
			}
			switch string(raw[start:i]) {
			case "nan", "-nan", "+nan", "NaN", "-NaN", "+NaN",
				"inf", "-inf", "+inf", "infinity", "-infinity", "+infinity",
				"Infinity", "-Infinity", "+Infinity":
				out = append(out, "null"...)
				continue
			}
		}
		out = append(out, raw[start:i]...)
	}
	// Do not conceal unrelated malformed output. Include the parser's reason
	// and byte offset rather than returning the original generic error.
	var value json.RawMessage
	if err := json.Unmarshal(out, &value); err != nil {
		if syntax, ok := err.(*json.SyntaxError); ok {
			return nil, fmt.Errorf("Mirage returned invalid JSON at byte %d: %w", syntax.Offset, err)
		}
		return nil, fmt.Errorf("Mirage returned invalid JSON: %w", err)
	}
	return out, nil
}

func jsonDelimiter(c byte) bool {
	switch c {
	case '{', '}', '[', ']', ':', ',', ' ', '\t', '\r', '\n':
		return true
	}
	return false
}
