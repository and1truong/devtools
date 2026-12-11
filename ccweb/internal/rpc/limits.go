package rpc

// MaxBody is the largest request body of /rpc (WR15).
const MaxBody = 1 << 20

// Limit caps the calls of one method that run at the same time.
type Limit struct {
	// Max is how many may run at once.
	Max int
	// Refusal is the error text of a call over the cap.
	Refusal string
}

// DefaultLimits are the caps of ccweb, keyed by "Service.Method". A generation
// of an insight is held for up to 5 minutes, and a browser keeps only six
// connections to one origin (docs/ccweb/00-overview.md D2).
var DefaultLimits = map[string]Limit{
	"Insights.Create": {Max: 3, Refusal: "Three insights are being generated already; wait for one to finish."},
}

// limiter is a semaphore that never waits.
type limiter struct {
	slots   chan struct{}
	refusal string
}

func newLimiter(l Limit) *limiter {
	return &limiter{slots: make(chan struct{}, l.Max), refusal: l.Refusal}
}

// acquire takes a slot, or reports false when all are taken.
func (l *limiter) acquire() bool {
	select {
	case l.slots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l *limiter) release() { <-l.slots }
