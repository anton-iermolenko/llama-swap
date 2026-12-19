package logmetrics

import (
	"context"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mostlygeek/llama-swap/internal/store"
)

const maxLine = 64 * 1024

type report struct {
	id      string
	seq     uint64
	group   *requestGroup
	updated time.Time
	values  map[string]float64
}

// Tracker is private to one managed process. Reports never cross model boundaries.
type Tracker struct {
	mu        sync.Mutex
	patterns  []*regexp.Regexp
	reasoning bool
	seq       uint64
	reports   []*report
	active    map[*ticket]struct{}
	group     *requestGroup
}

// Keep identities of overlapping HTTP operations until their group drains,
// including operations whose Activity row has already been stored.
type requestGroup struct {
	members    []*ticket
	concurrent bool
	invalid    bool
}

func New(c Config) (*Tracker, error) {
	patterns, err := c.compile()
	if err != nil {
		return nil, err
	}
	t := &Tracker{patterns: patterns, active: map[*ticket]struct{}{}}
	for _, pattern := range patterns {
		t.reasoning = t.reasoning || pattern.SubexpIndex("reasoning_tokens") >= 0
	}
	return t, nil
}

// Reset discards partial lines and summaries when the upstream restarts.
func (t *Tracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reports = nil
	if t.group != nil {
		t.group.invalid = true
	}
	for s := range t.active {
		s.group.invalid = true
	}
}

type lineWriter struct {
	t       *Tracker
	mu      sync.Mutex
	pending string
	discard bool
}

// Writer returns an independent line buffer for each stdout/stderr stream.
func (t *Tracker) Writer() io.Writer { return &lineWriter{t: t} }

func (w *lineWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, part := range strings.SplitAfter(string(data), "\n") {
		if part == "" {
			continue
		}
		if len(w.pending)+len(part) > maxLine {
			w.pending = ""
			w.discard = true
		}
		if !w.discard {
			w.pending += part
		}
		if strings.HasSuffix(part, "\n") {
			if !w.discard {
				w.t.line(strings.TrimSuffix(w.pending, "\n"))
			}
			w.pending = ""
			w.discard = false
		}
	}
	return len(data), nil
}

func (t *Tracker) line(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var lineReport *report
	for _, re := range t.patterns {
		match := re.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		values := map[string]float64{}
		id := ""
		for i, name := range re.SubexpNames() {
			if name == "" || match[i] == "" {
				continue
			}
			if name == "request_id" {
				id = match[i]
				continue
			}
			number := strings.ReplaceAll(match[i], ",", "")
			factor := 1.0
			if name == "prompt_per_second" || name == "tokens_per_second" {
				if strings.HasSuffix(number, "k") {
					number, factor = strings.TrimSuffix(number, "k"), 1000
				}
			}
			v, err := strconv.ParseFloat(number, 64)
			v *= factor
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				continue
			}
			if name != "prompt_per_second" && name != "tokens_per_second" && (v != math.Trunc(v) || v >= float64(math.MaxInt)) {
				continue
			}
			values[name] = v
		}
		if len(values) == 0 {
			continue
		}
		_, prompt := values["input_tokens"]
		_, output := values["output_tokens"]
		var current *report
		if prompt && output && lineReport != nil {
			current = lineReport
		}
		// A whole-prompt/output pair starts a new report, even for reused slot IDs.
		if current == nil && (!prompt || !output) {
			_, accepted := values["draft_acc_tokens"]
			_, drafted := values["draft_tokens"]
			if !accepted || !drafted {
				continue
			}
			current = lineReport
			if current == nil {
				current = t.acceptanceReport(id)
			}
		}
		if current == nil {
			if !prompt || !output {
				continue
			}
			t.seq++
			current = &report{id: id, seq: t.seq, group: t.group, values: map[string]float64{}}
			t.reports = append(t.reports, current)
			if len(t.reports) > 128 {
				t.reports = t.reports[len(t.reports)-128:]
			}
		}
		if !prompt || !output {
			// Supplemental lines contribute only the acceptance pair; all
			// speeds and request identity come from the completion summary.
			values = map[string]float64{"draft_acc_tokens": values["draft_acc_tokens"], "draft_tokens": values["draft_tokens"]}
		}
		for name, value := range values {
			current.values[name] = value
		}
		lineReport = current
		current.updated = time.Now()
	}
}

// An acceptance-only line must name the report, or follow a serial completion.
// QEngine's unkeyed counters cannot identify an operation during overlap.
func (t *Tracker) acceptanceReport(id string) *report {
	if id == "" && t.group != nil && t.group.concurrent {
		return nil
	}
	for i := len(t.reports) - 1; i >= 0; i-- {
		candidate := t.reports[i]
		if candidate.group != t.group || (id != "" && candidate.id != id) {
			continue
		}
		return candidate
	}
	return nil
}

type ticket struct {
	t        *Tracker
	seq      uint64
	group    *requestGroup
	known    bool
	tokens   store.TokenMetrics
	finished bool
}
type contextKey struct{}

// Request is installed only on metered chat requests. Counting and health probes
// cannot consume summaries or make a generation ambiguous.
type Request struct{ session *ticket }

func WithRequest(ctx context.Context) (context.Context, *Request) {
	r := &Request{}
	return context.WithValue(ctx, contextKey{}, r), r
}

func Attach(ctx context.Context, t *Tracker) {
	r, _ := ctx.Value(contextKey{}).(*Request)
	if r == nil || t == nil {
		return
	}
	r.Close()
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.active) == 0 {
		t.group = &requestGroup{}
	} else {
		t.group.concurrent = true
	}
	s := &ticket{t: t, seq: t.seq, group: t.group}
	if len(t.group.members) >= 128 {
		t.group.invalid = true
	} else {
		t.group.members = append(t.group.members, s)
	}
	t.active[s] = struct{}{}
	r.session = s
}

func (r *Request) Close() {
	if r == nil || r.session == nil {
		return
	}
	t := r.session.t
	t.mu.Lock()
	delete(t.active, r.session)
	if !r.session.known {
		r.session.group.invalid = true
	}
	t.mu.Unlock()
	r.session = nil
}

// Apply fills missing metrics when counts uniquely associate a log summary with
// a completed HTTP operation. It waits briefly for following log lines. Pending
// can continue matching after this wait without keeping the HTTP handler open.
func Apply(ctx context.Context, tokens *store.TokenMetrics) bool {
	r, _ := ctx.Value(contextKey{}).(*Request)
	if r == nil || r.session == nil {
		return false
	}
	s := r.session
	s.t.mu.Lock()
	s.tokens, s.known = *tokens, true
	s.t.mu.Unlock()
	if tokens.PromptPerSecond >= 0 && tokens.TokensPerSecond >= 0 && tokens.DraftTokens >= 0 && tokens.DraftAccTokens >= 0 &&
		(!s.t.reasoning || tokens.ReasoningTokens >= 0) {
		s.t.mu.Lock()
		s.finished = true
		s.t.mu.Unlock()
		return false
	}
	return apply(ctx, s, tokens, 250*time.Millisecond)
}

// Pending returns bounded background work for an already recorded operation.
// The caller owns its lifetime and must cancel it before closing the store.
// Retaining the ticket, rather than the request context, lets overlapping
// responses finish seconds apart without dropping the earlier operation.
func Pending(ctx context.Context) func(context.Context) (store.TokenMetrics, bool) {
	r, _ := ctx.Value(contextKey{}).(*Request)
	if r == nil || r.session == nil {
		return nil
	}
	s := r.session
	s.t.mu.Lock()
	defer s.t.mu.Unlock()
	if !s.known || s.finished || s.group.invalid {
		return nil
	}
	needsIdentity := false
	for _, other := range s.group.members {
		needsIdentity = needsIdentity || !other.known
	}
	hasSummary := false
	for _, candidate := range s.t.reports {
		hasSummary = hasSummary || (candidate.group == s.group && matchesOperation(candidate, s))
	}
	if !needsIdentity && !hasSummary {
		return nil
	}
	tokens := s.tokens
	return func(ctx context.Context) (store.TokenMetrics, bool) {
		changed := apply(ctx, s, &tokens, 5*time.Minute)
		return tokens, changed
	}
}

func apply(ctx context.Context, s *ticket, tokens *store.TokenMetrics, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	interval := 5 * time.Millisecond
	if timeout > time.Second {
		interval = 50 * time.Millisecond
	}
	poll := time.NewTicker(interval)
	defer poll.Stop()
	for {
		s.t.mu.Lock()
		if s.group.invalid {
			s.t.mu.Unlock()
			return false
		}
		var selected *report
		index := -1
		identitiesKnown := true
		for _, other := range s.group.members {
			if !other.known {
				identitiesKnown = false
				break
			}
		}
		for i, candidate := range s.t.reports {
			if candidate.group != s.group || !matchesOperation(candidate, s) {
				continue
			}
			for _, other := range s.group.members {
				if other != s && other.known && matchesOperation(candidate, other) {
					s.finished = true
					s.t.mu.Unlock()
					return false
				}
			}
			if selected != nil {
				s.finished = true
				s.t.mu.Unlock()
				return false
			}
			selected, index = candidate, i
		}
		if identitiesKnown && selected != nil && time.Since(selected.updated) >= 20*time.Millisecond {
			changed := merge(tokens, selected.values)
			s.finished = true
			s.t.reports = append(s.t.reports[:index], s.t.reports[index+1:]...)
			s.t.mu.Unlock()
			return changed
		}
		if timeout > time.Second && identitiesKnown && selected == nil {
			s.t.mu.Unlock()
			return false
		}
		s.t.mu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-deadline.C:
			return false
		case <-poll.C:
		}
	}
}

func matchesOperation(candidate *report, operation *ticket) bool {
	v, tokens := candidate.values, operation.tokens
	if candidate.seq <= operation.seq || int(v["input_tokens"]) != tokens.InputTokens || int(v["output_tokens"]) != tokens.OutputTokens {
		return false
	}
	cached, known := v["cache_tokens"]
	return !known || tokens.CachedTokens < 0 || int(cached) == tokens.CachedTokens
}

func merge(tokens *store.TokenMetrics, values map[string]float64) bool {
	changed := false
	if reasoning, ok := values["reasoning_tokens"]; ok && tokens.ReasoningTokens < 0 && reasoning >= 0 && reasoning <= float64(tokens.OutputTokens) {
		tokens.ReasoningTokens = int(reasoning)
		changed = true
	}
	for name, dst := range map[string]*float64{"prompt_per_second": &tokens.PromptPerSecond, "tokens_per_second": &tokens.TokensPerSecond} {
		if value, ok := values[name]; ok && *dst < 0 {
			*dst = value
			changed = true
		}
	}
	// Draft counters form a pair. Mixing an HTTP numerator with a log denominator
	// would silently produce an unrelated acceptance rate.
	accepted, hasAccepted := values["draft_acc_tokens"]
	drafted, hasDrafted := values["draft_tokens"]
	if tokens.DraftTokens < 0 && tokens.DraftAccTokens < 0 && hasAccepted && hasDrafted && accepted <= drafted {
		tokens.DraftTokens, tokens.DraftAccTokens = int(drafted), int(accepted)
		changed = true
	}
	return changed
}
