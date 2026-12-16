package browserproxy

import "testing"

func TestRequestOrigin(t *testing.T) {
	c := rewriteCtx{addr: "127.0.0.1:1", sessionID: "S", scheme: "https", host: "api.example.com"}
	cases := map[string]string{
		"": "https://api.example.com",
		"http://127.0.0.1:1/p/S/https~staging.example.com/app/x": "https://staging.example.com",
		"http://127.0.0.1:1/p/S/localhost:3000/":                 "http://localhost:3000",
		"http://127.0.0.1:1/p/OTHER/https~evil.com/":             "https://api.example.com",
		"https://elsewhere.test/":                                "https://api.example.com",
	}
	for ref, want := range cases {
		if got := c.requestOrigin(ref); got != want {
			t.Errorf("requestOrigin(%q) = %q, want %q", ref, got, want)
		}
	}
}
