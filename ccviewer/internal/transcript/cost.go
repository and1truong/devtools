package transcript

import (
	"bytes"
	"crypto/sha256"
	_ "embed" // the price table
	"encoding/json"
	"fmt"
	"regexp"
	"sync"
)

// Usage counts the tokens of one or more assistant messages. CacheWrite is all
// of the cache writes; the two durations are the part whose duration is known.
type Usage struct {
	Input        int64 `json:"input"`
	Output       int64 `json:"output"`
	CacheRead    int64 `json:"cacheRead"`
	CacheWrite   int64 `json:"cacheWrite"`
	CacheWrite5m int64 `json:"cacheWrite5m,omitempty"`
	CacheWrite1h int64 `json:"cacheWrite1h,omitempty"`
}

func (u *Usage) add(v Usage) {
	u.Input += v.Input
	u.Output += v.Output
	u.CacheRead += v.CacheRead
	u.CacheWrite += v.CacheWrite
	u.CacheWrite5m += v.CacheWrite5m
	u.CacheWrite1h += v.CacheWrite1h
}

func (u Usage) isZero() bool { return u == Usage{} }

// rates are USD per million tokens.
type rates struct {
	Input     float64 `json:"input"`
	Output    float64 `json:"output"`
	CacheRead float64 `json:"cacheRead"`
}

type modelPrice struct {
	ID string `json:"id"`
	rates
	// Long applies to a message whose prompt (input and cache tokens) is
	// longer than Above.
	Long *struct {
		Above int64 `json:"above"`
		rates
	} `json:"long"`
}

type priceTable struct {
	// The price of a cache write, as a multiple of the input price.
	CacheWrite5m float64      `json:"cacheWrite5m"`
	CacheWrite1h float64      `json:"cacheWrite1h"`
	Models       []modelPrice `json:"models"`

	byID map[string]*modelPrice
}

// The price table is data: update prices.json when prices change
// (docs/plan/03-gap-decisions.md G2). Cached summaries notice by themselves:
// CacheVersion includes a hash of the table.
//
//go:embed prices.json
var pricesJSON []byte

var prices = sync.OnceValue(func() priceTable {
	var t priceTable
	if err := json.Unmarshal(pricesJSON, &t); err != nil {
		panic("prices.json: " + err.Error())
	}
	t.byID = make(map[string]*modelPrice, len(t.Models))
	for i := range t.Models {
		t.byID[t.Models[i].ID] = &t.Models[i]
	}
	return t
})

// PriceData returns a copy of the embedded price table.
func PriceData() []byte { return bytes.Clone(pricesJSON) }

// CacheVersion identifies what a cached summary was computed with: the parser
// and the price table, given as the content of prices.json.
func CacheVersion(priceData []byte) string {
	sum := sha256.Sum256(priceData)
	return fmt.Sprintf("%d/%x", ParserVersion, sum[:6])
}

// modelName splits off what may follow a model id in a transcript: the date of
// a snapshot and a variant in brackets, as in "[1m]".
var modelName = regexp.MustCompile(`^(.*?)(-\d{8})?(\[[^\]]*\])?$`)

// Price returns the cost in USD of one message's usage. The model has to be an
// id of the table, optionally followed by a snapshot date and a variant; known
// is false, and the cost 0, for any other, so that a new model is never priced
// as its neighbour.
func Price(model string, u Usage) (cost float64, known bool) {
	table := prices()
	var found *modelPrice
	if m := modelName.FindStringSubmatch(model); m != nil {
		found = table.byID[m[1]]
	}
	if found == nil {
		return 0, false
	}
	r := found.rates
	if long := found.Long; long != nil && u.Input+u.CacheRead+u.CacheWrite > long.Above {
		r = long.rates
	}
	// A write whose duration is not recorded is priced as a 5 minute one.
	write5m := u.CacheWrite - u.CacheWrite1h
	cost = float64(u.Input)*r.Input +
		float64(u.Output)*r.Output +
		float64(u.CacheRead)*r.CacheRead +
		float64(write5m)*r.Input*table.CacheWrite5m +
		float64(u.CacheWrite1h)*r.Input*table.CacheWrite1h
	return cost / 1e6, true
}
