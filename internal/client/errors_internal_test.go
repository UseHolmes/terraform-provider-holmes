package client

import "testing"

func TestErrorDetail(t *testing.T) {
	cases := map[string]string{
		`{"detail": "Not found"}`:                 "Not found",
		`{"detail": [{"loc": ["body", "name"]}]}`: `[{"loc": ["body", "name"]}]`,
		`<html>Bad gateway</html>`:                "<html>Bad gateway</html>",
		``:                                        "no details in the answer",
	}
	for payload, want := range cases {
		if got := errorDetail([]byte(payload)); got != want {
			t.Errorf("errorDetail(%q) = %q, want %q", payload, got, want)
		}
	}
}
