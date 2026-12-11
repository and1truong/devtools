package artifacthost

import "testing"

func TestLabel(t *testing.T) {
	const hex = "0123456789abcdef"
	for _, c := range []struct {
		name string
		want string
		ok   bool
	}{
		{"h" + hex + ".localhost", "h" + hex, true},
		{"h" + hex[:15] + ".localhost", "", false},
		{"h" + hex + "0.localhost", "", false},
		{"h" + hex[:15] + "g.localhost", "", false},
		{"H" + hex + ".localhost", "", false}, // the caller lower-cases
		{"h" + hex + ".localhost.", "", false},
		{"h" + hex + ".localhost:8123", "", false}, // no port here
		{"h" + hex + ".example.com", "", false},
		{"x.h" + hex + ".localhost", "", false},
		{"h" + hex, "", false},
		{".localhost", "", false},
		{"", "", false},
	} {
		got, ok := Label(c.name)
		if got != c.want || ok != c.ok {
			t.Errorf("Label(%q) = %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestSpelling(t *testing.T) {
	const l = "h0123456789abcdef"
	for got, want := range map[string]string{
		Host(l, 8123):         "h0123456789abcdef.localhost:8123",
		Origin(l, 8123):       "http://h0123456789abcdef.localhost:8123",
		URL(l, 8123, "spike"): "http://h0123456789abcdef.localhost:8123/a/spike/",
		FrameSource(8123):     "http://*.localhost:8123",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
