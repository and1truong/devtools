package transcript

import (
	_ "embed" // the price table
	"encoding/json"
	"strings"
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
	Prefix string `json:"prefix"`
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
}

// The price table is data: update prices.json when prices change
// (docs/plan/03-gap-decisions.md G2), and raise ParserVersion with it.
//
//go:embed prices.json
var pricesJSON []byte

var prices = sync.OnceValue(func() priceTable {
	var t priceTable
	if err := json.Unmarshal(pricesJSON, &t); err != nil {
		panic("prices.json: " + err.Error())
	}
	return t
})

// Price returns the cost in USD of one message's usage. The model is matched by
// the longest prefix in the table; known is false, and the cost 0, when none
// matches.
func Price(model string, u Usage) (cost float64, known bool) {
	table := prices()
	var found *modelPrice
	for i := range table.Models {
		p := &table.Models[i]
		if strings.HasPrefix(model, p.Prefix) && (found == nil || len(p.Prefix) > len(found.Prefix)) {
			found = p
		}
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
