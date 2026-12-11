package services

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"devtools/core/appcore"

	"ccweb/internal/rpc"
)

// The generated client of ccviewer is the one client of both apps (D5): every
// bound method is served here or runs in the browser.

const (
	clientTS = "../../../ccviewer/frontend/src/mygo.ts"
	splitDoc = "../../rpc-split.json"
)

type split struct {
	Client []string          `json:"client"`
	Events map[string]string `json:"events"`
}

// tsMethod is a bind call of mygo.ts.
type tsMethod struct {
	name  string
	arity int
}

var (
	bindCall  = regexp.MustCompile(`bind<[^"]*>\("([A-Za-z]+\.[A-Za-z]+)", \(([^)]*)\) =>`)
	eventCall = regexp.MustCompile(`event<[^"]*>\("([A-Za-z]+)"`)
)

func readSplit(t *testing.T) split {
	t.Helper()
	data, err := os.ReadFile(splitDoc)
	if err != nil {
		t.Fatal(err)
	}
	var s split
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func readClient(t *testing.T) (methods []tsMethod, events []string) {
	t.Helper()
	data, err := os.ReadFile(clientTS)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range bindCall.FindAllStringSubmatch(string(data), -1) {
		methods = append(methods, tsMethod{m[1], mapperArity(m[2])})
	}
	for _, m := range eventCall.FindAllStringSubmatch(string(data), -1) {
		events = append(events, m[1])
	}
	return methods, events
}

// mapperArity counts the parameters of a mapper, "id: string, ...rest:
// string[]", by its top-level commas: types hold commas too.
func mapperArity(params string) int {
	if strings.TrimSpace(params) == "" {
		return 0
	}
	depth, n := 0, 1
	for _, c := range params {
		switch c {
		case '<', '[', '(', '{':
			depth++
		case '>', ']', ')', '}':
			depth--
		case ',':
			if depth == 0 {
				n++
			}
		}
	}
	return n
}

func TestMapperArity(t *testing.T) {
	for params, want := range map[string]int{
		"":                                     0,
		"id: string":                           1,
		"file: string, from: number":           2,
		"m: Record<string, string>, b: string": 2,
		"id: string, ...relPath: string[]":     2,
		"ids: string[]":                        1,
	} {
		if got := mapperArity(params); got != want {
			t.Errorf("%q: %d, want %d", params, got, want)
		}
	}
}

// registry is what startup registers.
func registry(t *testing.T) *rpc.Dispatcher {
	t.Helper()
	d := rpc.New()
	if err := d.Register(Served(&appcore.Holder{}, 1, nil, &appcore.PathGrants{}, nil)...); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestParity(t *testing.T) {
	methods, events := readClient(t)
	s := readSplit(t)
	if len(methods) != 46 {
		t.Fatalf("mygo.ts has %d bound methods, the plan counts 46", len(methods))
	}
	all := map[string]int{}
	for _, m := range methods {
		all[m.name] = m.arity
	}

	served := map[string]int{}
	for _, m := range registry(t).Methods() {
		served[m.Name] = m.Params
	}
	client := set(s.Client)
	if len(s.Client) != len(client) {
		t.Error("rpc-split.json lists a method twice")
	}

	for name := range served {
		if client[name] {
			t.Errorf("%s is served and also runs in the browser", name)
		}
		if _, ok := all[name]; !ok {
			t.Errorf("%s is served but the generated client has no such method", name)
		}
	}
	// served + client = everything the client binds.
	union := map[string]bool{}
	for _, group := range []map[string]bool{client, keys(served)} {
		for name := range group {
			union[name] = true
		}
	}
	if !reflect.DeepEqual(union, keys(all)) {
		t.Errorf("served and client together differ from the 46 bound methods:\n only in client.ts: %v\n only in the plan: %v",
			diff(keys(all), union), diff(union, keys(all)))
	}

	// A served method takes as many arguments as its mapper sends.
	for name, params := range served {
		if params != all[name] {
			t.Errorf("%s: Go takes %d parameters, the mapper sends %d", name, params, all[name])
		}
	}

	// Events: the plan names exactly the events the client has.
	var split []string
	for name := range s.Events {
		split = append(split, name)
	}
	sort.Strings(split)
	sort.Strings(events)
	if !slices.Equal(split, events) {
		t.Errorf("events: rpc-split.json %v, mygo.ts %v", split, events)
	}
}

func set(list []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range list {
		m[s] = true
	}
	return m
}

func keys[V any](m map[string]V) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func diff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
