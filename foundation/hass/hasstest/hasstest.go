// Package hasstest is a fake Home Assistant: a websocket server on
// 127.0.0.1 speaking the parts of the API the core uses, with states,
// statistics, forecasts and to-do items that a test (or `make run`) sets.
// The core's tests use it instead of the real one (CLAUDE.md: tests use a
// fake Home Assistant).
//
// It enforces doc 07's rule for the tablet: **any service call other than a
// Done script (script.*_done) fails**, so a test that calls anything else
// finds out.
package hasstest

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// State is one entity's state.
type State struct {
	State      string
	Attributes map[string]any
	Changed    time.Time
}

// Call is a service call the fake received and allowed.
type Call struct {
	Domain, Service string
	Data            map[string]any
}

// Server is the fake.
type Server struct {
	URL   string // http://127.0.0.1:port, as the tablet is configured with
	Token string // the token it accepts

	srv *httptest.Server

	mu         sync.Mutex
	states     map[string]State
	stats      map[string][]map[string]any
	forecasts  map[string][]map[string]any
	todo       map[string][]map[string]any
	labels     map[string][]string
	history    map[string][]HistoryState
	calls      []Call
	onCall     func(Call)
	conns      map[*conn]struct{}
	versionStr string
}

type conn struct {
	ws       *websocket.Conn
	mu       sync.Mutex
	entities map[int][]string // subscribe_entities ids, and their filter (nil: all)
	weather  map[int]string   // weather/subscribe_forecast ids, and the entity
}

// New starts a fake that accepts token.
func New(token string) *Server {
	s := &Server{
		Token:      token,
		states:     map[string]State{},
		stats:      map[string][]map[string]any{},
		forecasts:  map[string][]map[string]any{},
		todo:       map[string][]map[string]any{},
		labels:     map[string][]string{},
		history:    map[string][]HistoryState{},
		conns:      map[*conn]struct{}{},
		versionStr: "2026.11.3",
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/websocket", s.serve)
	s.srv = httptest.NewServer(mux)
	s.URL = s.srv.URL

	return s
}

// Close stops the fake.
func (s *Server) Close() {
	s.Drop()
	s.srv.Close()
}

// Drop ends every connection, as a restart of Home Assistant or a network
// blip would. The server keeps listening.
func (s *Server) Drop() {
	s.mu.Lock()
	conns := make([]*conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	for _, c := range conns {
		c.ws.CloseNow()
	}
}

// SetState sets an entity's state, and sends the change to every
// connection subscribed to it.
func (s *Server) SetState(entity, state string, attrs map[string]any) {
	s.mu.Lock()
	st := State{State: state, Attributes: attrs, Changed: time.Now()}
	_, existed := s.states[entity]
	s.states[entity] = st
	conns := s.connList()
	s.mu.Unlock()

	for _, c := range conns {
		c.mu.Lock()
		subs := maps.Clone(c.entities)
		c.mu.Unlock()

		for id, filter := range subs {
			if filter != nil && !slices.Contains(filter, entity) {
				continue
			}

			var ev map[string]any
			if existed {
				ev = map[string]any{"c": map[string]any{entity: map[string]any{"+": compressed(st)}}}
			} else {
				ev = map[string]any{"a": map[string]any{entity: compressed(st)}}
			}
			c.send(map[string]any{"id": id, "type": "event", "event": ev})
		}
	}
}

// RemoveState removes an entity, as deleting a helper in Home Assistant
// would.
func (s *Server) RemoveState(entity string) {
	s.mu.Lock()
	delete(s.states, entity)
	conns := s.connList()
	s.mu.Unlock()

	for _, c := range conns {
		c.mu.Lock()
		ids := make([]int, 0, len(c.entities))
		for id := range c.entities {
			ids = append(ids, id)
		}
		c.mu.Unlock()

		for _, id := range ids {
			c.send(map[string]any{"id": id, "type": "event", "event": map[string]any{"r": []string{entity}}})
		}
	}
}

// SetStatistics sets what recorder/statistics_during_period answers for a
// statistic id: rows of {"start": ms, "end": ms, "change": x, "mean": y},
// already in the units the caller asks for. Each row answers with only the
// types a query asks for. A row may give "sum" instead of "change", and its
// change is then the recorder's: its sum less the newest sum before it, or
// the whole sum for the statistic's first row. Rows answer in order of
// start. Asked by month, it answers each month whole, as the recorder does
// (months); asked by anything else, every row is an hour.
func (s *Server) SetStatistics(id string, rows []map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats[id] = rows
}

// SetForecast sets a weather entity's daily forecast, and sends it to every
// connection subscribed to it.
func (s *Server) SetForecast(entity string, days []map[string]any) {
	s.mu.Lock()
	s.forecasts[entity] = days
	conns := s.connList()
	s.mu.Unlock()

	for _, c := range conns {
		c.mu.Lock()
		var ids []int
		for id, e := range c.weather {
			if e == entity {
				ids = append(ids, id)
			}
		}
		c.mu.Unlock()

		for _, id := range ids {
			c.send(map[string]any{"id": id, "type": "event", "event": map[string]any{"type": "daily", "forecast": days}})
		}
	}
}

// SetTodo sets a to-do list's items, as todo/item/list answers them.
func (s *Server) SetTodo(entity string, items []map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.todo[entity] = items
}

// SetLabels sets an entity's labels in the registry, by label id.
func (s *Server) SetLabels(entity string, labels ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.labels[entity] = labels
}

// HistoryState is one state in an entity's history.
type HistoryState struct {
	State string
	At    time.Time
}

// SetHistory sets an entity's recorded states, oldest first, as
// history/history_during_period answers them.
func (s *Server) SetHistory(entity string, states []HistoryState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history[entity] = states
}

// OnCall runs f for every allowed service call, after it is recorded: a
// test's way to make a Done script do what the real one does.
func (s *Server) OnCall(f func(Call)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onCall = f
}

// Calls is every allowed service call so far.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

// Connections is how many clients are connected and signed in.
func (s *Server) Connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

func (s *Server) connList() []*conn {
	out := make([]*conn, 0, len(s.conns))
	for c := range s.conns {
		out = append(out, c)
	}
	return out
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(16 << 20)
	defer ws.CloseNow()

	ctx := r.Context()
	c := &conn{ws: ws, entities: map[int][]string{}, weather: map[int]string{}}

	c.send(map[string]any{"type": "auth_required", "ha_version": s.versionStr})

	var auth struct {
		Type        string `json:"type"`
		AccessToken string `json:"access_token"`
	}
	if !read(ctx, ws, &auth) || auth.Type != "auth" {
		return
	}
	if auth.AccessToken != s.Token {
		c.send(map[string]any{"type": "auth_invalid", "message": "Invalid access token or password"})
		return
	}
	c.send(map[string]any{"type": "auth_ok", "ha_version": s.versionStr})

	s.mu.Lock()
	s.conns[c] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
	}()

	for {
		var msg map[string]any
		if !read(ctx, ws, &msg) {
			return
		}
		s.handle(c, msg)
	}
}

func (s *Server) handle(c *conn, msg map[string]any) {
	id := int(num(msg["id"]))
	typ, _ := msg["type"].(string)

	ok := func(result any) {
		c.send(map[string]any{"id": id, "type": "result", "success": true, "result": result})
	}
	fail := func(code, message string) {
		c.send(map[string]any{"id": id, "type": "result", "success": false, "error": map[string]any{"code": code, "message": message}})
	}

	switch typ {
	case "ping":
		c.send(map[string]any{"id": id, "type": "pong"})

	case "get_states":
		s.mu.Lock()
		var out []map[string]any
		for e, st := range s.states {
			out = append(out, map[string]any{"entity_id": e, "state": st.State, "attributes": st.Attributes})
		}
		s.mu.Unlock()
		ok(out)

	case "subscribe_entities":
		var filter []string
		if ids, has := msg["entity_ids"].([]any); has {
			for _, v := range ids {
				if e, isStr := v.(string); isStr {
					filter = append(filter, e)
				}
			}
		}

		c.mu.Lock()
		c.entities[id] = filter
		c.mu.Unlock()
		ok(nil)

		s.mu.Lock()
		all := map[string]any{}
		for e, st := range s.states {
			if filter == nil || slices.Contains(filter, e) {
				all[e] = compressed(st)
			}
		}
		s.mu.Unlock()
		c.send(map[string]any{"id": id, "type": "event", "event": map[string]any{"a": all}})

	case "weather/subscribe_forecast":
		entity, _ := msg["entity_id"].(string)
		if t, _ := msg["forecast_type"].(string); t != "daily" {
			fail("invalid_format", "the fake has daily forecasts only")
			return
		}

		c.mu.Lock()
		c.weather[id] = entity
		c.mu.Unlock()
		ok(nil)

		s.mu.Lock()
		days, has := s.forecasts[entity]
		s.mu.Unlock()
		if has {
			c.send(map[string]any{"id": id, "type": "event", "event": map[string]any{"type": "daily", "forecast": days}})
		}

	case "recorder/statistics_during_period":
		out := map[string]any{}
		s.mu.Lock()
		if ids, has := msg["statistic_ids"].([]any); has {
			start := parseTime(msg["start_time"])
			end := parseTime(msg["end_time"])
			types, _ := msg["types"].([]any)
			for _, v := range ids {
				sid, _ := v.(string)
				if p, _ := msg["period"].(string); p == "month" {
					if rows := months(s.stats[sid], start, end); rows != nil {
						out[sid] = rows
					}
					continue
				}
				var rows []map[string]any
				for _, row := range s.stats[sid] {
					t := time.UnixMilli(int64(num(row["start"])))
					if t.Before(start) || (!end.IsZero() && !t.Before(end)) {
						continue
					}
					// Only the types asked for, as the recorder answers:
					// a caller asking for the wrong one gets nothing.
					out := map[string]any{"start": row["start"], "end": row["end"]}
					for _, k := range types {
						if name, _ := k.(string); row[name] != nil {
							out[name] = row[name]
						}
					}
					// A row with a sum and no change of its own answers
					// the recorder's change: its sum less the newest sum
					// before it, or less zero when it has none. So the
					// first row a statistic ever has gives its whole sum.
					if _, has := row["change"]; !has && row["sum"] != nil && slices.Contains(types, any("change")) {
						out["change"] = num(row["sum"]) - sumBefore(s.stats[sid], t)
					}
					rows = append(rows, out)
				}
				slices.SortFunc(rows, func(a, b map[string]any) int { return cmp.Compare(num(a["start"]), num(b["start"])) })
				if rows != nil {
					out[sid] = rows
				}
			}
		}
		s.mu.Unlock()
		ok(out)

	case "config/entity_registry/list_for_display":
		var list []map[string]any
		s.mu.Lock()
		for id, l := range s.labels {
			list = append(list, map[string]any{"ei": id, "lb": l})
		}
		s.mu.Unlock()
		ok(map[string]any{"entity_categories": map[string]any{}, "entities": list})

	case "history/history_during_period":
		// As Home Assistant answers with minimal_response: the state in
		// force at the start, then each change, "lu" in seconds.
		start := parseTime(msg["start_time"])
		end := parseTime(msg["end_time"])
		out := map[string]any{}
		s.mu.Lock()
		ids, _ := msg["entity_ids"].([]any)
		for _, v := range ids {
			id, _ := v.(string)
			var rows []map[string]any
			for i, h := range s.history[id] {
				if !end.IsZero() && !h.At.Before(end) {
					break
				}
				if h.At.Before(start) {
					if i+1 < len(s.history[id]) && !s.history[id][i+1].At.After(start) {
						continue
					}
					rows = append(rows, map[string]any{"s": h.State, "lu": float64(start.UnixMilli()) / 1000})
					continue
				}
				rows = append(rows, map[string]any{"s": h.State, "lu": float64(h.At.UnixMilli()) / 1000})
			}
			if rows != nil {
				out[id] = rows
			}
		}
		s.mu.Unlock()
		ok(out)

	case "todo/item/list":
		entity, _ := msg["entity_id"].(string)
		s.mu.Lock()
		items, has := s.todo[entity]
		s.mu.Unlock()
		if !has {
			fail("not_found", "entity not found")
			return
		}
		ok(map[string]any{"items": items})

	case "call_service":
		domain, _ := msg["domain"].(string)
		service, _ := msg["service"].(string)
		data, _ := msg["service_data"].(map[string]any)

		// docs/07: the tablet may call the Done scripts and nothing else.
		if domain != "script" || !strings.HasSuffix(service, "_done") {
			fail("unauthorized", "the fake allows only script.*_done (docs/07)")
			return
		}

		call := Call{Domain: domain, Service: service, Data: data}
		s.mu.Lock()
		s.calls = append(s.calls, call)
		hook := s.onCall
		s.mu.Unlock()

		if hook != nil {
			hook(call)
		}
		ok(map[string]any{"context": map[string]any{"id": "fake"}})

	default:
		fail("unknown_command", "the fake doesn't know "+typ)
	}
}

func (c *conn) send(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.ws.Write(ctx, websocket.MessageText, data)
}

func read(ctx context.Context, ws *websocket.Conn, v any) bool {
	_, data, err := ws.Read(ctx)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}

// compressed is a state as subscribe_entities sends it: s, a, lc.
func compressed(st State) map[string]any {
	attrs := st.Attributes
	if attrs == nil {
		attrs = map[string]any{}
	}
	return map[string]any{"s": st.State, "a": attrs, "lc": float64(st.Changed.UnixMilli()) / 1000}
}

// months answers rows by month, as the recorder does: each month whole,
// every month from the one holding start to the one holding end, even when
// end is the month's first instant. Months are UTC here; the recorder's are
// Home Assistant's own time zone. Each gives its last sum.
func months(rows []map[string]any, start, end time.Time) []map[string]any {
	last := map[time.Time]map[string]any{}
	for _, r := range rows {
		t := time.UnixMilli(int64(num(r["start"]))).UTC()
		m := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		if m.After(end) || !m.AddDate(0, 1, 0).After(start) {
			continue
		}
		if prev, has := last[m]; !has || num(r["start"]) > num(prev["start"]) {
			last[m] = r
		}
	}

	var out []map[string]any
	for _, m := range slices.SortedFunc(maps.Keys(last), func(a, b time.Time) int { return a.Compare(b) }) {
		row := map[string]any{"start": float64(m.UnixMilli()), "end": float64(m.AddDate(0, 1, 0).UnixMilli())}
		if sum := last[m]["sum"]; sum != nil {
			row["sum"] = sum
		}
		out = append(out, row)
	}
	return out
}

// sumBefore is the sum of the newest of rows that starts before t, or zero.
func sumBefore(rows []map[string]any, t time.Time) float64 {
	var newest time.Time
	var sum float64
	for _, r := range rows {
		rt := time.UnixMilli(int64(num(r["start"])))
		if r["sum"] != nil && rt.Before(t) && rt.After(newest) {
			newest, sum = rt, num(r["sum"])
		}
	}
	return sum
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

func parseTime(v any) time.Time {
	s, _ := v.(string)
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
