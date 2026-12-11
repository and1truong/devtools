package services

import (
	"context"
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

// Shapes: the JSON names, the optionality and the type of every field of what
// ccweb answers with (Info) and of what Artifacts takes and returns, against
// the interfaces of the generated client. TestParity above sees only method
// names and argument counts; a renamed or retyped field would pass it and the
// page would read undefined.

// tsField is one line of an exported interface of mygo.ts.
type tsField struct {
	typ      string
	optional bool
}

var (
	tsInterface = regexp.MustCompile(`(?m)^export interface ([A-Za-z0-9_]+) \{\n((?:.*\n)*?)\}$`)
	tsFieldLine = regexp.MustCompile(`^  ([A-Za-z0-9_]+)(\?)?: (.+);$`)
)

// readInterfaces parses the interfaces of the generated file: one field per
// line, comments skipped. It is a reader of this one generated format, not of
// TypeScript.
func readInterfaces(t *testing.T) map[string]map[string]tsField {
	t.Helper()
	data, err := os.ReadFile(clientTS)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]tsField{}
	for _, m := range tsInterface.FindAllStringSubmatch(string(data), -1) {
		fields := map[string]tsField{}
		for _, line := range strings.Split(m[2], "\n") {
			if f := tsFieldLine.FindStringSubmatch(line); f != nil {
				fields[f[1]] = tsField{typ: f[3], optional: f[2] == "?"}
			}
		}
		out[m[1]] = fields
	}
	return out
}

// goField is a field as the JSON of Go has it.
type goField struct {
	typ      reflect.Type
	optional bool
}

// goFields lists the JSON fields of a struct: tag name, omitempty/omitzero as
// optional, embedded structs without a name flattened, "-" and unexported
// skipped. The server never sends a field omitted here, and always sends one
// that is not omitempty.
func goFields(t reflect.Type) map[string]goField {
	out := map[string]goField{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, hasTag := f.Tag.Lookup("json")
		name, opts, _ := strings.Cut(tag, ",")
		if tag == "-" || (!f.IsExported() && !f.Anonymous) {
			continue
		}
		if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
			for k, v := range goFields(f.Type) {
				out[k] = v
			}
			continue
		}
		if !hasTag || name == "" {
			name = f.Name
		}
		out[name] = goField{typ: f.Type, optional: strings.Contains(","+opts+",", ",omitempty,") || strings.Contains(","+opts+",", ",omitzero,")}
	}
	return out
}

// tsTypeOf is the TypeScript spelling of a Go type in the generated file.
func tsTypeOf(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Pointer:
		return tsTypeOf(t.Elem())
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		return tsTypeOf(t.Elem()) + "[]"
	case reflect.Map:
		return "Record<" + tsTypeOf(t.Key()) + ", " + tsTypeOf(t.Elem()) + ">"
	case reflect.Struct:
		return t.Name()
	}
	return "unknown"
}

// structsIn adds the struct types a type is made of (through pointers, slices
// and maps) to the set.
func structsIn(t reflect.Type, seen map[string]reflect.Type) {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array:
		structsIn(t.Elem(), seen)
	case reflect.Map:
		structsIn(t.Elem(), seen)
	case reflect.Struct:
		if _, ok := seen[t.Name()]; ok {
			return
		}
		seen[t.Name()] = t
		for _, f := range goFields(t) {
			structsIn(f.typ, seen)
		}
	}
}

// wireTypes returns the structs of Info and of every parameter and result of
// the methods of Artifacts, by name.
func wireTypes() map[string]reflect.Type {
	seen := map[string]reflect.Type{}
	structsIn(reflect.TypeOf(Info{}), seen)
	ctx := reflect.TypeOf((*context.Context)(nil)).Elem()
	errType := reflect.TypeOf((*error)(nil)).Elem()
	svc := reflect.TypeOf(&Artifacts{})
	for i := 0; i < svc.NumMethod(); i++ {
		m := svc.Method(i).Type
		for j := 1; j < m.NumIn(); j++ { // 0 is the receiver
			if m.In(j) != ctx {
				structsIn(m.In(j), seen)
			}
		}
		for j := 0; j < m.NumOut(); j++ {
			if m.Out(j) != errType {
				structsIn(m.Out(j), seen)
			}
		}
	}
	return seen
}

func TestWireShapesMatchTheClient(t *testing.T) {
	ts := readInterfaces(t)
	if len(ts) < 30 {
		t.Fatalf("read %d interfaces of mygo.ts, expected dozens: the reader no longer matches the generated format", len(ts))
	}
	types := wireTypes()
	// The roots must have been found, or the loop below would check nothing.
	for _, name := range []string{"Info", "Artifact", "ArtifactCreate", "ArtifactCreated", "ArtifactInspection",
		"ArtifactList", "ArtifactPatch", "ArtifactSource", "ArtifactView", "ArtifactTag", "MDPreview", "ArtifactSourceFile"} {
		if _, ok := types[name]; !ok {
			t.Errorf("%s was not reached from Info and the Artifacts methods", name)
		}
	}
	for name, typ := range types {
		want, ok := ts[name]
		if !ok {
			t.Errorf("%s: Go sends it, mygo.ts has no such interface", name)
			continue
		}
		got := goFields(typ)
		for field, g := range got {
			w, ok := want[field]
			switch {
			case !ok:
				t.Errorf("%s.%s: sent by Go, not in the interface", name, field)
			case w.optional != g.optional:
				t.Errorf("%s.%s: Go optional=%v (omitempty), interface optional=%v", name, field, g.optional, w.optional)
			case w.typ != tsTypeOf(g.typ):
				t.Errorf("%s.%s: Go type is %s, interface says %s", name, field, tsTypeOf(g.typ), w.typ)
			}
		}
		for field := range want {
			if _, ok := got[field]; !ok {
				t.Errorf("%s.%s: in the interface, never sent by Go", name, field)
			}
		}
	}
}
