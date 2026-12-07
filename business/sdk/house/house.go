// Package house is the house as Home Assistant reports it, for the
// screens: the connection's state, every entity's current state, the
// weather, and the month so far of the measures doc 10 keeps (water, the
// heating's and the cooling's run hours).
//
// It stays connected by itself: a dropped connection is redialled with a
// growing wait, a refused token much more slowly (it won't fix itself), and
// whatever was last known stays, with the time it was known, so a screen
// can show it faded with its age rather than blank or, worse, as current
// (docs/05, "When Home Assistant can't be reached").
//
// Which entities mean what comes from the house's own description, the
// "house" setting put on the tablet at provisioning (docs/11), never from
// the code: this repository is public and holds no entity of the real
// house.
package house

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jroedel/house-tablet/foundation/hass"
)

// Config is the house's description, the "house" setting's JSON. Every
// field may be missing: what isn't named isn't shown.
type Config struct {
	// Weather is the forecast's weather entity, weather.<name>.
	Weather string `json:"weather"`

	Water struct {
		// Meter is the water meter's statistic id: the city meter, whole
		// house, irrigation included.
		Meter string `json:"meter"`

		// Irrigation is the irrigation's own flow statistic, for indoor =
		// meter - irrigation (docs/10).
		Irrigation string `json:"irrigation"`

		// DollarsPerGallon is the published rate, for "about $31"
		// (docs/10, open question 3).
		DollarsPerGallon float64 `json:"dollars_per_gallon"`
	} `json:"water"`

	// Heating is the statistic ids of the heating's 0/1 sensors, one per
	// system, each kept as a measurement: an hour's mean is the share of
	// the hour it ran, so the hourly means add up to its run hours
	// (docs/10). Counters of run hours were the first idea; the site
	// already had these sensors, with their history, and a counter added
	// now would start from zero.
	Heating []string `json:"heating"`

	// Cooling is the same for the cooling: each system's 0/1 sensor, beside
	// its heating one in the site, whose hourly means add up to the hours
	// it cooled.
	Cooling []string `json:"cooling"`

	// Outdoor is the outdoor temperature's statistic id, a measurement
	// whose hourly means give the month's heating degree-days (docs/10).
	Outdoor string `json:"outdoor"`
}

// ParseConfig reads the "house" setting. Empty is an empty house, not an
// error: a tablet not yet provisioned.
func ParseConfig(s string) (Config, error) {
	var c Config
	if s == "" {
		return c, nil
	}
	if err := json.Unmarshal([]byte(s), &c); err != nil {
		return c, fmt.Errorf("the house setting: %w", err)
	}
	return c, nil
}

// Status is the connection's state.
type Status int

const (
	NotConfigured Status = iota // no address or token on the tablet yet
	Connecting                  // the first try, not yet answered
	Connected
	Unreachable // the network, or Home Assistant down
	Refused     // the token: wrong, revoked, its user removed
)

// Entity is one entity's state.
type Entity struct {
	State      string
	Attributes map[string]any
	Changed    time.Time

	// Labels are the entity's labels in Home Assistant's registry, by id:
	// how the site marks what an entity is for (the alerts, docs/09),
	// without a list of names in this repository.
	Labels []string
}

// Weather is today's forecast.
type Weather struct {
	Known     bool
	Condition string // Home Assistant's word: sunny, partlycloudy, rainy...
	High      float64
	Low       float64
	HasLow    bool
	Unit      string // °F or °C, from the weather entity
	AsOf      time.Time
}

// Month is a measure's month so far, and the whole of last month.
type Month struct {
	Known bool
	Value float64

	// Newest is the end of the newest hour this month with a reading, or
	// zero when none has come in. For the water meter, which reports a few
	// times a day, it can be hours behind AsOf, and it is what this
	// month's gallons a day are counted over (PerDay).
	Newest time.Time

	// AsOf is when Home Assistant was read.
	AsOf time.Time

	// Indoor is whether Value and LastWhole are indoor water, the meter
	// less the irrigation hour by hour (IndoorHour): set when the house
	// names its irrigation, so Home shows the water the house itself is
	// responsible for (Jeff, 7 Dec 2026).
	Indoor bool

	// LastWhole is the whole of last month: for water, what this month's
	// gallons a day are compared with (Jeff, 7 Dec 2026, docs/10); for
	// run hours, what tells the season on the 1st, before anything has run.
	// HasLastWhole is false when there is no record of last month at all,
	// which isn't a month of zero: a meter added last week has nothing to
	// compare with.
	LastWhole    float64
	HasLastWhole bool
}

// MinCovered is the least time a month's readings must cover before its
// gallons a day are compared. A few hours' average is noise: one laundry
// morning on the 1st would read as "40% more".
const MinCovered = 24 * time.Hour

// PerDay is total a day over from to to, and false when that is shorter
// than MinCovered.
//
// Why a day's average, against the whole of last month's (Jeff, 7 Dec
// 2026): the house doesn't use more water at the start of a month than at
// the end, so the question is whether it is using more than it usually
// does, not more than it had by the same date. And counting this month
// only up to its newest reading, rather than up to now, takes the meter's
// lateness out of it: comparing a total up to the newest reading with last
// month's total up to now's date always leaned towards "less".
func PerDay(total float64, from, to time.Time) (float64, bool) {
	d := to.Sub(from)
	if d < MinCovered {
		return 0, false
	}
	return total / d.Hours() * 24, true
}

// SeasonHours is how many hours a system must run, this month or in the
// whole of last month, to be in season: half an hour, so a line never
// reads "0 hours".
const SeasonHours = 0.5

// InSeason is whether run hours belong on Home (Jeff, 6 Dec 2026, docs/10):
// heating or cooling is shown in the months it runs and the month after,
// so Home has three lines most of the year rather than a line of "0 hours"
// for half of it. The month after, because on the 1st nothing has run yet,
// and the heating that ran all of last month is still the season.
func (m Month) InSeason() bool {
	return m.Known && (m.Value >= SeasonHours || m.LastWhole >= SeasonHours)
}

// Snapshot is everything the screens read, at one moment.
type Snapshot struct {
	Status  Status
	Since   time.Time // when Status began
	Weather Weather
	Water   Month // gallons, the whole meter
	Heating Month // hours, every system together
	Cooling Month // hours, every system together
}

// Settings is what New needs.
type Settings struct {
	URL, Token string
	Config     Config
	Log        *slog.Logger
	Location   *time.Location
	Now        func() time.Time

	// RetryMin and RetryMax bound the wait between tries after a dropped
	// connection; RetryRefused is the wait after a refused token. Zero
	// means the defaults: 2 s, 1 min, 5 min.
	RetryMin, RetryMax, RetryRefused time.Duration

	// StatsEvery is how often the month's measures are read again; zero
	// is 15 minutes. The water meter reports a few times a day (docs/10).
	StatsEvery time.Duration
}

// House holds the house's state and keeps it current.
type House struct {
	set Settings

	mu        sync.Mutex
	status    Status
	since     time.Time
	entities  map[string]Entity
	labels    map[string][]string
	weather   Weather
	water     Month
	heating   Month
	cooling   Month
	conn      *hass.Conn
	listeners map[chan struct{}]struct{}
}

// New makes a House; Run connects it.
func New(set Settings) *House {
	if set.Log == nil {
		set.Log = slog.New(slog.DiscardHandler)
	}
	if set.Location == nil {
		set.Location = time.Local
	}
	if set.Now == nil {
		set.Now = time.Now
	}
	if set.RetryMin == 0 {
		set.RetryMin = 2 * time.Second
	}
	if set.RetryMax == 0 {
		set.RetryMax = time.Minute
	}
	if set.RetryRefused == 0 {
		set.RetryRefused = 5 * time.Minute
	}
	if set.StatsEvery == 0 {
		set.StatsEvery = 15 * time.Minute
	}

	h := &House{
		set:       set,
		entities:  map[string]Entity{},
		listeners: map[chan struct{}]struct{}{},
		since:     set.Now(),
	}
	if set.URL != "" && set.Token != "" {
		h.status = Connecting
	}

	return h
}

// Run keeps the house connected until ctx ends.
func (h *House) Run(ctx context.Context) {
	if h.set.URL == "" || h.set.Token == "" {
		<-ctx.Done()
		return
	}

	wait := h.set.RetryMin
	for ctx.Err() == nil {
		conn, err := hass.Dial(ctx, h.set.URL, h.set.Token)

		switch {
		case err == nil:
			wait = h.set.RetryMin
			h.set.Log.Info("home assistant: connected", "version", conn.Version)
			h.setConn(conn)
			h.setStatus(Connected)

			err = h.session(ctx, conn)
			conn.Close()
			h.setConn(nil)
			if ctx.Err() != nil {
				return
			}
			h.set.Log.Warn("home assistant: connection ended", "err", err)
			h.setStatus(Unreachable)

		case errors.Is(err, hass.ErrAuth):
			h.set.Log.Error("home assistant: the token was refused")
			h.setStatus(Refused)
			sleep(ctx, h.set.RetryRefused)
			continue

		default:
			h.set.Log.Warn("home assistant: can't reach it", "err", err, "retry_in", wait)
			h.setStatus(Unreachable)
		}

		sleep(ctx, wait)
		wait = min(wait*2, h.set.RetryMax)
	}
}

// session reads one connection until it ends.
func (h *House) session(ctx context.Context, conn *hass.Conn) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	entities, err := conn.Subscribe(ctx, map[string]any{"type": "subscribe_entities"})
	if err != nil {
		return fmt.Errorf("subscribing to the entities: %w", err)
	}

	var forecast <-chan json.RawMessage
	if w := h.set.Config.Weather; w != "" {
		forecast, err = conn.Subscribe(ctx, map[string]any{"type": "weather/subscribe_forecast", "entity_id": w, "forecast_type": "daily"})
		if err != nil {
			// The weather is one line on Home; without it the rest still works.
			h.set.Log.Warn("home assistant: no forecast", "entity", w, "err", err)
			forecast = nil
		}
	}

	h.readLabels(ctx, conn)
	h.readStats(ctx, conn)
	tick := time.NewTicker(h.set.StatsEvery)
	defer tick.Stop()

	for {
		select {
		case raw, ok := <-entities:
			if !ok {
				return conn.Err()
			}
			h.applyEntities(raw)

		case raw, ok := <-forecast:
			if !ok {
				forecast = nil
				continue
			}
			h.applyForecast(raw)

		case <-tick.C:
			h.readLabels(ctx, conn)
			h.readStats(ctx, conn)

		case <-conn.Done():
			return conn.Err()

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Snapshot is the house now.
func (h *House) Snapshot() Snapshot {
	h.mu.Lock()
	defer h.mu.Unlock()

	// The unit is read now, not when the forecast came: the forecast and
	// the weather entity arrive on two subscriptions in either order, and a
	// forecast that came first would otherwise keep no unit until the next.
	w := h.weather
	if e, ok := h.entities[h.set.Config.Weather]; ok && w.Known {
		w.Unit, _ = e.Attributes["temperature_unit"].(string)
	}

	return Snapshot{Status: h.status, Since: h.since, Weather: w, Water: h.water, Heating: h.heating, Cooling: h.cooling}
}

// Entity is one entity's last known state.
func (h *House) Entity(id string) (Entity, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	e, ok := h.entities[id]
	e.Labels = h.labels[id]
	return e, ok
}

// Config is the house's description, as it was started with.
func (h *House) Config() Config { return h.set.Config }

// Entities is every entity's last known state, for a caller that looks for
// a pattern (the maintenance board's tasks, the alerts).
func (h *House) Entities() map[string]Entity {
	h.mu.Lock()
	defer h.mu.Unlock()

	out := maps.Clone(h.entities)
	for id, l := range h.labels {
		if e, ok := out[id]; ok {
			e.Labels = l
			out[id] = e
		}
	}
	return out
}

// Command sends a command on the current connection: the way a Done is
// recorded, and a to-do list read. It fails at once when not connected.
func (h *House) Command(ctx context.Context, cmd map[string]any) (json.RawMessage, error) {
	h.mu.Lock()
	conn := h.conn
	h.mu.Unlock()

	if conn == nil {
		return nil, ErrNotConnected
	}
	return conn.Command(ctx, cmd)
}

// ErrNotConnected is a command asked for while Home Assistant isn't
// connected.
var ErrNotConnected = errors.New("not connected to home assistant")

// Changes returns a channel that receives whenever anything in the house
// changes (at most one waiting at a time: a reader that falls behind sees
// one change, then reads the house as it is), and a function to stop.
func (h *House) Changes() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)

	h.mu.Lock()
	h.listeners[ch] = struct{}{}
	h.mu.Unlock()

	return ch, func() {
		h.mu.Lock()
		delete(h.listeners, ch)
		h.mu.Unlock()
	}
}

// changed tells every listener. Called with h.mu held.
func (h *House) changed() {
	for ch := range h.listeners {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (h *House) setStatus(s Status) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.status != s {
		h.status = s
		h.since = h.set.Now()
		h.changed()
	}
}

func (h *House) setConn(c *hass.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.conn = c
}

// compressedState is an entity as subscribe_entities sends it.
type compressedState struct {
	S  *string        `json:"s"`
	A  map[string]any `json:"a"`
	LC float64        `json:"lc"`
	LU float64        `json:"lu"`
}

// applyEntities takes one subscribe_entities event: "a" adds or replaces
// whole entities, "c" changes them ("+" what is new, "-" the attributes
// removed), "r" removes them.
func (h *House) applyEntities(raw json.RawMessage) {
	var ev struct {
		A map[string]compressedState `json:"a"`
		C map[string]struct {
			Plus  *compressedState `json:"+"`
			Minus *struct {
				A []string `json:"a"`
			} `json:"-"`
		} `json:"c"`
		R []string `json:"r"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		h.set.Log.Warn("home assistant: an entities event that doesn't parse", "err", err)
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	for id, st := range ev.A {
		e := Entity{Attributes: st.A, Changed: stamp(st.LC, st.LU)}
		if st.S != nil {
			e.State = *st.S
		}
		if e.Attributes == nil {
			e.Attributes = map[string]any{}
		}
		h.entities[id] = e
	}

	for id, ch := range ev.C {
		e, ok := h.entities[id]
		if !ok {
			e = Entity{Attributes: map[string]any{}}
		}

		// Copied before changing: Entities hands out the maps.
		attrs := maps.Clone(e.Attributes)
		if attrs == nil {
			attrs = map[string]any{}
		}

		if p := ch.Plus; p != nil {
			if p.S != nil {
				e.State = *p.S
			}
			maps.Copy(attrs, p.A)
			if t := stamp(p.LC, p.LU); !t.IsZero() {
				e.Changed = t
			}
		}
		if m := ch.Minus; m != nil {
			for _, k := range m.A {
				delete(attrs, k)
			}
		}

		e.Attributes = attrs
		h.entities[id] = e
	}

	for _, id := range ev.R {
		delete(h.entities, id)
	}

	h.changed()
}

// stamp is a compressed state's time: last changed, or else last updated,
// in seconds since 1970 as a float.
func stamp(lc, lu float64) time.Time {
	s := lc
	if s == 0 {
		s = lu
	}
	if s == 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(s * 1000))
}

// applyForecast takes one weather/subscribe_forecast event and keeps
// today's day: the entry dated today in the tablet's zone, or else the
// first.
func (h *House) applyForecast(raw json.RawMessage) {
	var ev struct {
		Forecast []struct {
			Datetime    string   `json:"datetime"`
			Condition   string   `json:"condition"`
			Temperature *float64 `json:"temperature"`
			TempLow     *float64 `json:"templow"`
		} `json:"forecast"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil || len(ev.Forecast) == 0 {
		return
	}

	now := h.set.Now().In(h.set.Location)
	day := ev.Forecast[0]
	for _, f := range ev.Forecast {
		if t, err := time.Parse(time.RFC3339, f.Datetime); err == nil && sameDay(t.In(h.set.Location), now) {
			day = f
			break
		}
	}
	if day.Temperature == nil {
		return
	}

	w := Weather{Known: true, Condition: day.Condition, High: *day.Temperature, AsOf: h.set.Now()}
	if day.TempLow != nil {
		w.Low, w.HasLow = *day.TempLow, true
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.weather = w
	h.changed()
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// readLabels reads which entities carry which labels, from the registry's
// list for display: the one a non-admin user may read, as the frontend
// does. Read when a session begins and with the statistics after, so a
// label the site adds shows within a quarter of an hour. A failure keeps
// what was known; the entities' own attributes still work without it.
func (h *House) readLabels(ctx context.Context, conn *hass.Conn) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	raw, err := conn.Command(ctx, map[string]any{"type": "config/entity_registry/list_for_display"})
	if err != nil {
		h.set.Log.Warn("home assistant: the labels", "err", err)
		return
	}

	var list struct {
		Entities []struct {
			ID     string   `json:"ei"`
			Labels []string `json:"lb"`
		} `json:"entities"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		h.set.Log.Warn("home assistant: the labels", "err", err)
		return
	}

	labels := map[string][]string{}
	for _, e := range list.Entities {
		if len(e.Labels) > 0 {
			labels[e.ID] = e.Labels
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	h.labels = labels
	h.changed()
}

// readStats reads the month so far of water, heating and cooling, and the
// whole of last month (Month.LastWhole). A failure keeps what was known
// before.
func (h *House) readStats(ctx context.Context, conn *hass.Conn) {
	now := h.set.Now().In(h.set.Location)
	thisStart, lastStart := MonthWindows(now)

	read := func(ids []string, kind string) (Month, error) {
		var m Month
		if len(ids) == 0 {
			return m, nil
		}

		v, newest, err := sumStat(ctx, conn, ids, thisStart, now, kind)
		if err != nil {
			return m, err
		}
		m = Month{Known: true, Value: v, Newest: newest, AsOf: h.set.Now()}

		if whole, had, err := sumStat(ctx, conn, ids, lastStart, thisStart, kind); err == nil {
			m.LastWhole, m.HasLastWhole = whole, !had.IsZero()
		}
		return m, nil
	}

	// Water: the meter alone, or indoor when the irrigation is named. Last
	// month's indoor water needs the irrigation's record of last month as
	// well as the meter's: without it, the meter alone would be compared
	// with indoor water, irrigation and all.
	readWater := func() (Month, error) {
		meter, irr := h.set.Config.Water.Meter, h.set.Config.Water.Irrigation
		switch {
		case meter == "":
			return Month{}, nil
		case irr == "":
			return read([]string{meter}, "change")
		}

		ids := []string{meter, irr}
		this, err := hourly(ctx, conn, ids, thisStart, now, "change")
		if err != nil {
			return Month{}, err
		}
		v, newest := indoor(this[meter], this[irr])
		m := Month{Known: true, Indoor: true, Value: v, Newest: newest, AsOf: h.set.Now()}

		if last, err := hourly(ctx, conn, ids, lastStart, thisStart, "change"); err == nil && len(last[meter]) > 0 && len(last[irr]) > 0 {
			m.LastWhole, _ = indoor(last[meter], last[irr])
			m.HasLastWhole = true
		}
		return m, nil
	}

	w, werr := readWater()
	ht, herr := read(h.set.Config.Heating, "mean")
	ct, cerr := read(h.set.Config.Cooling, "mean")

	h.mu.Lock()
	defer h.mu.Unlock()

	if werr != nil {
		h.set.Log.Warn("home assistant: water statistics", "err", werr)
	} else if w.Known {
		h.water = w
	}
	if herr != nil {
		h.set.Log.Warn("home assistant: heating statistics", "err", herr)
	} else if ht.Known {
		h.heating = ht
	}
	if cerr != nil {
		h.set.Log.Warn("home assistant: cooling statistics", "err", cerr)
	} else if ct.Known {
		h.cooling = ct
	}
	h.changed()
}

// MonthWindows is the start of this month and the start of last month,
// which ends where this one starts.
func MonthWindows(now time.Time) (thisStart, lastStart time.Time) {
	y, m, _ := now.Date()
	thisStart = time.Date(y, m, 1, 0, 0, 0, 0, now.Location())
	return thisStart, thisStart.AddDate(0, -1, 0)
}

// IndoorHour is an hour's indoor water: the meter's gallons less the
// irrigation's, never below zero. The two meters don't agree to the gallon
// (the house meter counts about 96% of what the irrigation's does), and an
// hour where irrigation read a little more than the house meter is an hour
// of no indoor use, not of negative use.
func IndoorHour(meter, irrigation float64) float64 { return max(0, meter-irrigation) }

// indoor is the indoor water of the hours the meter has, and the end of
// its newest. Only the meter's hours: the irrigation's statistic is
// current, the meter's up to a day behind, and the irrigation of an hour
// the meter hasn't reported yet is in none of the meter's water.
func indoor(meter, irrigation map[int64]float64) (total float64, newest time.Time) {
	for start, g := range meter {
		total += IndoorHour(g, irrigation[start])
		if end := time.UnixMilli(start).Add(time.Hour); end.After(newest) {
			newest = end
		}
	}
	return total, newest
}

// sumStat adds up the statistics ids between start and end (hourly), and
// newest is the end of the newest hour with a value, zero when there is
// none.
func sumStat(ctx context.Context, conn *hass.Conn, ids []string, start, end time.Time, kind string) (total float64, newest time.Time, err error) {
	byID, err := hourly(ctx, conn, ids, start, end, kind)
	if err != nil {
		return 0, time.Time{}, err
	}
	for _, hours := range byID {
		for start, v := range hours {
			total += v
			if end := time.UnixMilli(start).Add(time.Hour); end.After(newest) {
				newest = end
			}
		}
	}
	return total, newest, nil
}

// hourly is the statistics ids between start and end, hour by hour, by id
// and then by the hour's start in milliseconds: kind "change" for a counter
// (the water meter, in gallons: Home Assistant converts), "mean" for a 0/1
// sensor, whose hourly mean is the share of the hour it was on, so the sum
// is the hours it ran. An hour with no value is left out, and so is a
// counter's first row when it is the statistic's first ever
// (FirstChangeKnown).
func hourly(ctx context.Context, conn *hass.Conn, ids []string, start, end time.Time, kind string) (map[string]map[int64]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	types := []string{kind}
	if kind == "change" {
		types = append(types, "sum")
	}
	raw, err := conn.Command(ctx, map[string]any{
		"type":          "recorder/statistics_during_period",
		"start_time":    start.UTC().Format(time.RFC3339),
		"end_time":      end.UTC().Format(time.RFC3339),
		"statistic_ids": ids,
		"period":        "hour",
		"types":         types,
		"units":         map[string]string{"volume": "gal"},
	})
	if err != nil {
		return nil, err
	}

	type answer struct {
		Start  float64  `json:"start"` // milliseconds since 1970
		Change *float64 `json:"change"`
		Sum    *float64 `json:"sum"`
		Mean   *float64 `json:"mean"`
	}
	var rows map[string][]answer
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}

	out := map[string]map[int64]float64{}
	for id, rs := range rows {
		// In order of time, which Home Assistant answers in anyway: which
		// row is first matters to FirstChangeKnown.
		slices.SortFunc(rs, func(a, b answer) int { return cmp.Compare(a.Start, b.Start) })

		hours := map[int64]float64{}
		for i, r := range rs {
			v := r.Change
			if kind == "mean" {
				v = r.Mean
			}
			if kind == "change" && i == 0 {
				known, err := FirstChangeKnown(ctx, conn, id, start, r.Change, r.Sum)
				if err != nil {
					return nil, err
				}
				if !known {
					v = nil
				}
			}
			if v != nil {
				hours[int64(r.Start)] += *v
			}
		}
		out[id] = hours
	}
	return out, nil
}

// Commander sends Home Assistant one command and returns its result: a
// *hass.Conn, or a test's stub.
type Commander interface {
	Command(ctx context.Context, cmd map[string]any) (json.RawMessage, error)
}

// FirstChangeKnown reports whether the change of a counter's first row in
// a window starting at start is a change at all.
//
// Home Assistant answers a row's change as its sum less the newest sum
// before it, and when the statistic has no row before it, less zero. So the
// first row a statistic ever has carries its whole sum as its change. For a
// counter Home Assistant compiles itself that is nothing, because the sum
// starts at zero; but an integration that imports a meter's statistics
// (a water utility's portal, say) starts the sum at the meter's register,
// and the month it was added would show a lifetime of water as one hour's
// use: millions of gallons in a month of thousands.
//
// The first row is suspect only when its change equals its sum, which
// costs nothing to see in the same answer. Only then is Home Assistant
// asked whether the statistic has any row before start. With none, the
// first row's change is unknown: it is the register, not the hour's use,
// and it isn't counted. With some, the sum before was zero and the change
// is real. A change of zero is the same either way and is not asked about.
//
// It is asked by month, so the answer is short, and then, if it must be,
// by the hours of one month. Home Assistant answers a month whole: asked
// for the months up to the 1st of December, it answers December too, with
// all of December's rows in it, and asked up to the 15th of November, it
// answers November to its end. So a month that ends by start is a row
// before start, but the month that holds start says nothing either way:
// for that one, its hours before start are asked. (The first version took
// any month as a row before, and on the wall the month the meter was added
// still showed the register: the month asked about was the month itself.)
//
// Rejected: asking for the statistic's whole history once and remembering
// where it starts (a second answer to keep right, for a question that
// arises in one month of a meter's life), and subtracting the first row's
// sum from the window's last (the same as adding the changes, and as wrong).
func FirstChangeKnown(ctx context.Context, cmd Commander, id string, start time.Time, change, sum *float64) (bool, error) {
	if change == nil || sum == nil || *change != *sum || *change == 0 {
		return true, nil
	}

	months, err := periods(ctx, cmd, id, time.Unix(0, 0), start, "month")
	if err != nil {
		return false, fmt.Errorf("is %s new: %w", id, err)
	}

	for _, m := range months {
		if !m.end.After(start) {
			return true, nil
		}
	}
	for _, m := range months {
		if !m.start.Before(start) {
			continue
		}
		hours, err := periods(ctx, cmd, id, m.start, start, "hour")
		if err != nil {
			return false, fmt.Errorf("is %s new: %w", id, err)
		}
		for _, h := range hours {
			if h.start.Before(start) {
				return true, nil
			}
		}
	}
	return false, nil
}

// period is when one row of a statistic starts and ends.
type period struct{ start, end time.Time }

// periods is the rows Home Assistant answers for id between start and end,
// by hour or by month, as their times only.
func periods(ctx context.Context, cmd Commander, id string, start, end time.Time, by string) ([]period, error) {
	raw, err := cmd.Command(ctx, map[string]any{
		"type":          "recorder/statistics_during_period",
		"start_time":    start.UTC().Format(time.RFC3339),
		"end_time":      end.UTC().Format(time.RFC3339),
		"statistic_ids": []string{id},
		"period":        by,
		"types":         []string{"sum"},
	})
	if err != nil {
		return nil, err
	}

	var rows map[string][]struct {
		Start float64 `json:"start"` // milliseconds since 1970
		End   float64 `json:"end"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}

	out := make([]period, 0, len(rows[id]))
	for _, r := range rows[id] {
		out = append(out, period{time.UnixMilli(int64(r.Start)), time.UnixMilli(int64(r.End))})
	}
	return out, nil
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
