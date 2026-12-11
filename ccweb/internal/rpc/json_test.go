package rpc

import (
	"strings"
	"testing"
	"time"
)

func TestMarshalOptions(t *testing.T) {
	type v struct {
		S []string       `json:"s"`
		M map[string]int `json:"m"`
		D time.Duration  `json:"d"`
		T string         `json:"t"`
	}
	got, err := Marshal(v{D: 3 * time.Second, T: "a\u2028b"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"s":[],"m":{},"d":3000000000,"t":"a\u2028b"}`
	if string(got) != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

func TestUnmarshalIsCaseSensitive(t *testing.T) {
	var x struct {
		Name string `json:"name"`
	}
	if err := Unmarshal([]byte(`{"NAME":"a"}`), &x); err != nil || x.Name != "" {
		t.Errorf("x = %+v, err = %v", x, err)
	}
	if err := Unmarshal([]byte(`{"name":"a"}`), &x); err != nil || x.Name != "a" {
		t.Errorf("x = %+v, err = %v", x, err)
	}
	if err := Unmarshal([]byte(strings.Repeat("[", 3)), &x); err == nil {
		t.Error("garbage decoded")
	}
}
