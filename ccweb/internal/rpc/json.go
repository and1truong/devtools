// Package rpc is the dispatcher behind POST /rpc/{Service}/{Method}. It mirrors
// MyGo's ipc.go (v0.11.1), so that a bound method behaves in ccweb as it does in
// ccviewer: the same service names, the same argument rules, the same JSON.
package rpc

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// encodeOptions are MyGo's for every value that crosses the boundary. The
// defaults of encoding/json/v2 matter to the frontend: nil slices and maps
// encode as [] and {}, and field names match case-sensitively.
var encodeOptions = json.JoinOptions(
	jsonv1.FormatDurationAsNano(true),
	jsontext.EscapeForJS(true),
)

// decodeOptions are encodeOptions for what pages send. A JavaScript string may
// hold half of a surrogate pair, which JSON.stringify writes as an escape that
// is no character: it decodes as U+FFFD, as MyGo does.
var decodeOptions = json.JoinOptions(
	encodeOptions,
	jsontext.AllowInvalidUTF8(true),
)

// Marshal encodes v as MyGo does. The events of the SSE hub use it too.
func Marshal(v any) ([]byte, error) { return json.Marshal(v, encodeOptions) }

// Unmarshal decodes data into v as MyGo does.
func Unmarshal(data []byte, v any) error { return json.Unmarshal(data, v, decodeOptions) }
