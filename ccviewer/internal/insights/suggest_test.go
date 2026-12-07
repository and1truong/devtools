package insights

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitSuggestion(t *testing.T) {
	const body = "TL;DR: x\n\n## Done\n- y"
	got, s := splitSuggestion(body + "\n\nSUGGEST: " +
		`{"title":" Beans ","project":" Garden ","tags":["Soil Mix","beans","BEANS"],"reason":"  two\n  words  "}` + "\n\n")
	want := &Suggestion{Title: "Beans", Project: "Garden", Tags: []string{"beans", "soil-mix"}, Reason: "two words"}
	if got != body || !reflect.DeepEqual(s, want) {
		t.Errorf("%q, %+v", got, s)
	}

	// Without a line that can be read, the answer stays as it is.
	for _, answer := range []string{
		body,
		body + "\nSUGGEST: not json",
		body + "\nSUGGEST: [1]",
		body + "\nSUGGEST: null",
		body + "\nSUGGEST: {\"title\":\"a\"}\nand more",
		"SUGGEST: {\"title\":\"a\"}\n" + body,
	} {
		if got, s := splitSuggestion(answer); got != answer || s != nil {
			t.Errorf("%q: %q, %+v", answer, got, s)
		}
	}

	// A line with nothing to keep is removed all the same.
	if got, s := splitSuggestion(body + "\n  SUGGEST:{\"reason\":\"why\"}"); got != body || s != nil {
		t.Errorf("only a reason: %q, %+v", got, s)
	}
	if got, s := splitSuggestion(`SUGGEST: {"title":"a"}`); got != "" || s == nil {
		t.Errorf("only the line: %q, %+v", got, s)
	}
}

func TestCleanSuggestion(t *testing.T) {
	many := `["g","f","e","d","c","b","a"]`
	for name, c := range map[string]struct {
		json string
		want *Suggestion
	}{
		"title of 100":      {`{"title":"` + strings.Repeat("é", 100) + `"}`, &Suggestion{Title: strings.Repeat("é", 100)}},
		"title too long":    {`{"title":"` + strings.Repeat("é", 101) + `","tags":["a"]}`, &Suggestion{Tags: []string{"a"}}},
		"title of 2 lines":  {`{"title":"a\nb","tags":["a"]}`, &Suggestion{Tags: []string{"a"}}},
		"invalid project":   {`{"project":"` + strings.Repeat("p", 81) + `","title":"t"}`, &Suggestion{Title: "t"}},
		"six tags":          {`{"tags":` + many + `}`, &Suggestion{Tags: []string{"a", "b", "c", "d", "e", "f"}}},
		"a tag too long":    {`{"title":"t","tags":["ok","` + strings.Repeat("x", 41) + `"]}`, &Suggestion{Title: "t"}},
		"wrong types":       {`{"title":5,"project":["p"],"tags":"a","reason":{}}`, nil},
		"wrong tags only":   {`{"title":"t","tags":[1],"reason":7}`, &Suggestion{Title: "t"}},
		"reason of 160":     {`{"title":"t","reason":"` + strings.Repeat("é", 200) + `"}`, &Suggestion{Title: "t", Reason: strings.Repeat("é", 160)}},
		"all empty":         {`{"title":"","project":" ","tags":[" "],"reason":"r"}`, nil},
		"nothing in object": {`{}`, nil},
	} {
		if _, got := splitSuggestion("x\nSUGGEST: " + c.json); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
