package rpc

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"reflect"
	"runtime/debug"
	"sort"

	"devtools/core/redact"
)

var (
	contextType = reflect.TypeFor[context.Context]()
	errorType   = reflect.TypeFor[error]()
)

// Dispatcher calls the exported methods of the registered services.
type Dispatcher struct {
	methods map[string]*method
	limits  map[string]*limiter
	maxBody int64
}

// Option changes a Dispatcher.
type Option func(*Dispatcher)

// WithLimits replaces DefaultLimits.
func WithLimits(limits map[string]Limit) Option {
	return func(d *Dispatcher) {
		d.limits = map[string]*limiter{}
		for name, l := range limits {
			d.limits[name] = newLimiter(l)
		}
	}
}

// WithMaxBody replaces MaxBody.
func WithMaxBody(n int64) Option { return func(d *Dispatcher) { d.maxBody = n } }

// New returns a Dispatcher with no services.
func New(opts ...Option) *Dispatcher {
	d := &Dispatcher{methods: map[string]*method{}, maxBody: MaxBody}
	WithLimits(DefaultLimits)(d)
	for _, o := range opts {
		o(d)
	}
	return d
}

type method struct {
	name     string // "Service.Method"
	fn       reflect.Value
	ctx      bool
	params   []reflect.Type // without the context
	variadic bool
	hasErr   bool
	hasValue bool
}

// Method describes a registered method, for the parity test.
type Method struct {
	// Name is "Service.Method".
	Name string
	// Params counts the parameters without the context; a variadic one counts
	// as one.
	Params int
}

// Register adds services. A service is named after its type, as MyGo names
// it, and every exported method of the pointer type is callable. A leading
// context.Context parameter gets the context of the request; missing trailing
// arguments are zero values; a variadic last parameter takes the remaining
// ones; results are (T, error), error, T or none.
func (d *Dispatcher) Register(services ...any) error {
	for _, svc := range services {
		v := reflect.ValueOf(svc)
		if !v.IsValid() {
			return errors.New("rpc: cannot register nil")
		}
		t := v.Type()
		base := t
		if base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		if base.Name() == "" {
			return fmt.Errorf("rpc: cannot register %s: type has no name", t)
		}
		if t.NumMethod() == 0 {
			return fmt.Errorf("rpc: %s has no exported methods", t)
		}
		for i := range t.NumMethod() {
			m := t.Method(i)
			name := base.Name() + "." + m.Name
			if _, taken := d.methods[name]; taken {
				return fmt.Errorf("rpc: %s is already registered", name)
			}
			mi, err := newMethod(name, v.Method(m.Index))
			if err != nil {
				return err
			}
			d.methods[name] = mi
		}
	}
	return nil
}

func newMethod(name string, fn reflect.Value) (*method, error) {
	ft := fn.Type()
	mi := &method{name: name, fn: fn, variadic: ft.IsVariadic()}
	start := 0
	if ft.NumIn() > 0 && ft.In(0) == contextType {
		mi.ctx = true
		start = 1
	}
	for i := start; i < ft.NumIn(); i++ {
		mi.params = append(mi.params, ft.In(i))
	}
	switch ft.NumOut() {
	case 0:
	case 1:
		if ft.Out(0) == errorType {
			mi.hasErr = true
		} else {
			mi.hasValue = true
		}
	case 2:
		if ft.Out(1) != errorType {
			return nil, fmt.Errorf("rpc: %s: the second result must be an error", name)
		}
		mi.hasValue, mi.hasErr = true, true
	default:
		return nil, fmt.Errorf("rpc: %s: at most a value and an error", name)
	}
	return mi, nil
}

// Methods lists what is registered, by name.
func (d *Dispatcher) Methods() []Method {
	list := make([]Method, 0, len(d.methods))
	for _, m := range d.methods {
		list = append(list, Method{Name: m.name, Params: len(m.params)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// argError is an argument that does not decode: a 400, not a failed call.
type argError struct{ msg string }

func (e *argError) Error() string { return e.msg }

// Handle answers one request of POST /rpc/{service}/{method}. The caller has
// checked the method, the origin, the content type and the cookie.
func (d *Dispatcher) Handle(w http.ResponseWriter, r *http.Request, service, name string) {
	w.Header().Set("Cache-Control", "no-store")
	m := d.methods[service+"."+name]
	if m == nil {
		WriteError(w, http.StatusNotFound, "unknown method")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, d.maxBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			WriteError(w, http.StatusRequestEntityTooLarge, "request too large")
		} else {
			WriteError(w, http.StatusBadRequest, "cannot read the request")
		}
		return
	}
	var args []jsontext.Value
	if err := Unmarshal(body, &args); err != nil {
		WriteError(w, http.StatusBadRequest, redact.String("invalid arguments: "+err.Error()))
		return
	}
	in, err := m.decode(r.Context(), args)
	if err != nil {
		WriteError(w, http.StatusBadRequest, redact.String(err.Error()))
		return
	}
	if l := d.limits[m.name]; l != nil {
		if !l.acquire() {
			WriteError(w, http.StatusUnprocessableEntity, l.refusal)
			return
		}
		defer l.release()
	}
	result, err := m.invoke(in)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, redact.Error(err).Error())
		return
	}
	out, err := marshalRecovered(result)
	if err != nil {
		log.Printf("rpc: %s: cannot encode the result: %s", m.name, redact.String(err.Error()))
		WriteError(w, http.StatusInternalServerError, "cannot encode the result")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(out)
}

// marshalRecovered is Marshal, with a panic of a result's MarshalJSON turned
// into an error (the caller logs it redacted and answers with a JSON error), as
// invoke does for the method itself.
func marshalRecovered(v any) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	return Marshal(v)
}

// decode makes the arguments of a call, as MyGo's call does: the context
// first, a zero value for each missing argument, the rest into the variadic
// parameter.
func (m *method) decode(ctx context.Context, args []jsontext.Value) ([]reflect.Value, error) {
	in := make([]reflect.Value, 0, len(m.params)+1)
	if m.ctx {
		in = append(in, reflect.ValueOf(ctx))
	}
	last := len(m.params) - 1
	for i, t := range m.params {
		if m.variadic && i == last {
			for j := i; j < len(args); j++ {
				v, err := decodeArg(args[j], t.Elem(), j)
				if err != nil {
					return nil, err
				}
				in = append(in, v)
			}
			break
		}
		if i >= len(args) {
			in = append(in, reflect.Zero(t))
			continue
		}
		v, err := decodeArg(args[i], t, i)
		if err != nil {
			return nil, err
		}
		in = append(in, v)
	}
	return in, nil
}

func decodeArg(raw jsontext.Value, t reflect.Type, i int) (reflect.Value, error) {
	v := reflect.New(t)
	if err := Unmarshal(raw, v.Interface()); err != nil {
		return reflect.Value{}, &argError{fmt.Sprintf("invalid argument %d: %v", i+1, err)}
	}
	return v.Elem(), nil
}

// invoke calls the method. It recovers a panic as an error, redacted, and logs
// it with a redacted stack: MyGo would send and log the panic value as it is,
// ccviewer's RedactErrors middleware does not.
func (m *method) invoke(in []reflect.Value) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			msg := redact.String(fmt.Sprintf("panic: %v", r))
			log.Printf("panic in %s: %s\n%s", m.name, msg, redact.String(string(debug.Stack())))
			result, err = nil, errors.New(msg)
		}
	}()
	call := m.fn.Call(in)
	if m.hasErr {
		if e := call[len(call)-1]; !e.IsNil() {
			return nil, e.Interface().(error)
		}
	}
	if m.hasValue {
		return call[0].Interface(), nil
	}
	return nil, nil
}

// WriteError replies {"error": msg} with the status.
func WriteError(w http.ResponseWriter, status int, msg string) {
	body, err := Marshal(struct {
		Error string `json:"error"`
	}{msg})
	if err != nil {
		body = []byte(`{"error":"error"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}
