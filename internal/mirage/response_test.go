package mirage

import (
	"strings"
	"testing"
)

func TestNormalizeResponse(t *testing.T) {
	for _, tt := range []struct{ name, input, want string }{
		{"OCR regression", `{"text":[{"string":"T","score":-nan},{"string":"6.20","score":0.434}]}`, `{"text":[{"string":"T","score":null},{"string":"6.20","score":0.434}]}`},
		{"non-finite numbers", `[nan,-nan,+nan,NaN,-NaN,+NaN,inf,-inf,+inf,infinity,-infinity,+infinity,Infinity,-Infinity,+Infinity]`, `[null,null,null,null,null,null,null,null,null,null,null,null,null,null,null]`},
		{"strings and escapes", `{"nan":"-nan, inf, \"NaN\" \\ infinity","score":-nan}`, `{"nan":"-nan, inf, \"NaN\" \\ infinity","score":null}`},
		{"finite JSON unchanged", " {\"score\":0.123456789123456789,\"n\":1e-9,\"value\":null}\n", " {\"score\":0.123456789123456789,\"n\":1e-9,\"value\":null}\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeResponse([]byte(tt.input))
			if err != nil || string(got) != tt.want {
				t.Fatalf("got %s, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestNormalizeResponseRejectsMalformedJSON(t *testing.T) {
	for _, input := range []string{`{"score":-nan`, `{"score":nanosecond}`, `{"score":-nan trailing}`, `{"score":undefined}`, `{"text":"unterminated`, `{"score":-nan,}`, "", `{}{}`} {
		if got, err := normalizeResponse([]byte(input)); err == nil || got != nil || !strings.Contains(err.Error(), "invalid JSON at byte") {
			t.Errorf("%q: got %s, %v", input, got, err)
		}
	}
}
