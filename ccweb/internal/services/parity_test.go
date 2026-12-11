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
// bound method is served here, runs in the browser, or waits for a slice.

const (
	clientTS = "../../../ccviewer/frontend/src/mygo.ts"
	splitDoc = "../../rpc-split.json"
)

type split struct {
	Client  []string          `json:"client"`
	Events  map[string]string `json:"events"`
	Pending []string          `json:"pending"`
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
	if err := d.Register(Served(&appcore.Holder{}, 1, nil)...); err != nil {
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
	pending := set(s.Pending)
	if len(s.Client) != len(client) || len(s.Pending) != len(pending) {
		t.Error("rpc-split.json lists a method twice")
	}

	for name := range served {
		if client[name] {
			t.Errorf("%s is served and also runs in the browser", name)
		}
		if pending[name] {
			t.Errorf("%s is served and also pending", name)
		}
		if _, ok := all[name]; !ok {
			t.Errorf("%s is served but the generated client has no such method", name)
		}
	}
	for name := range client {
		if pending[name] {
			t.Errorf("%s is a client method and also pending", name)
		}
	}
	// served + client + pending = everything the client binds.
	union := map[string]bool{}
	for _, group := range []map[string]bool{client, pending, keys(served)} {
		for name := range group {
			union[name] = true
		}
	}
	if !reflect.DeepEqual(union, keys(all)) {
		t.Errorf("served, client and pending together differ from the 46 bound methods:\n only in client.ts: %v\n only in the plan: %v",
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

// The methods that wait for a slice must exist where they will come from, with
// the arity the client sends, so that registering them later changes nothing.
func TestPendingCoreMethodsMatchTheirFacades(t *testing.T) {
	s := readSplit(t)
	methods, _ := readClient(t)
	arity := map[string]int{}
	for _, m := range methods {
		arity[m.name] = m.arity
	}
	holder := &appcore.Holder{}
	d := rpc.New()
	if err := d.Register(appcore.NewSessions(holder), appcore.NewProjects(holder), appcore.NewTags(holder), appcore.NewInsights(holder)); err != nil {
		t.Fatal(err)
	}
	facade := map[string]int{}
	for _, m := range d.Methods() {
		facade[m.Name] = m.Params
	}
	for _, name := range s.Pending {
		if strings.HasPrefix(name, "Artifacts.") {
			continue // ccweb's own, from W6
		}
		params, ok := facade[name]
		if !ok {
			t.Errorf("%s is pending but no core facade has it", name)
		} else if params != arity[name] {
			t.Errorf("%s: facade takes %d parameters, the mapper sends %d", name, params, arity[name])
		}
	}
	// And every method of the facades is served or pending: none is forgotten.
	pending := set(s.Pending)
	served := map[string]bool{}
	for _, m := range registry(t).Methods() {
		served[m.Name] = true
	}
	for name := range facade {
		if !pending[name] && !served[name] {
			t.Errorf("%s is in a core facade, neither served nor pending", name)
		}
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
