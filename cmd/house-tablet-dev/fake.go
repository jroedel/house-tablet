package main

import (
	"strings"
	"sync"
	"time"

	"github.com/jroedel/house-tablet/foundation/hass/hasstest"
)

// fakeToken is the invented house's token: not a secret, nothing real.
const fakeToken = "example-token"

// fakeHouse is the "house" setting for the invented house.
const fakeHouse = `{
  "weather": "weather.example_home",
  "water": {"meter": "sensor.example_water_meter", "irrigation": "sensor.example_irrigation", "dollars_per_gallon": 0.0108},
  "heating": ["sensor.example_heating_hours"]
}`

// exampleHouse fills a fake Home Assistant with an invented house, as the
// mockups draw it (design/mockups/screens-calm.html): nothing here is the
// real house.
func exampleHouse(fake *hasstest.Server, loc *time.Location) {
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	fake.SetState("weather.example_home", "partlycloudy", map[string]any{"temperature_unit": "°F", "friendly_name": "Home"})
	fake.SetForecast("weather.example_home", []map[string]any{
		{"datetime": today.Add(12 * time.Hour).Format(time.RFC3339), "condition": "partlycloudy", "temperature": 64.0, "templow": 41.0},
		{"datetime": today.Add(36 * time.Hour).Format(time.RFC3339), "condition": "rainy", "temperature": 55.0, "templow": 44.0},
	})

	// Water: about 574 gallons a day this month; last month a little more.
	var water, heat []map[string]any
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	for t := monthStart.AddDate(0, -1, 0); t.Before(now); t = t.Add(time.Hour) {
		gallons := 20.0
		if t.Before(monthStart) {
			gallons = 21.2
		}
		water = append(water, row(t, gallons))
		if t.Hour() >= 5 && t.Hour() < 8 {
			heat = append(heat, row(t, 0.6))
		}
	}
	fake.SetStatistics("sensor.example_water_meter", water)
	fake.SetStatistics("sensor.example_heating_hours", heat)

	exampleTasks(fake, today)
}

// exampleTasks is the invented maintenance board, as the mockup draws it,
// and Done scripts that do what the site's do (ha_maintenance.py): move
// "last done" forward, never back, mark the task ok, and log it.
func exampleTasks(fake *hasstest.Server, today time.Time) {
	type task struct {
		id, name, room, status, how string
		last, next                  time.Time
	}
	tasks := map[string]task{}
	for _, t := range []task{
		{"dryer_lint_housing", "Dryer lint housing", "Laundry", "overdue", "Unplug the dryer, take the back panel off and vacuum the housing.", today.AddDate(0, 0, -41), today.AddDate(0, 0, -9)},
		{"washer_clean", "Washer clean", "Laundry", "overdue", "Run the empty washer hot, with one cup of white vinegar.", today.AddDate(0, 0, -33), today.AddDate(0, 0, -2)},
		{"dryer_deep_clean", "Dryer deep clean", "Laundry", "due soon", "", today.AddDate(0, -6, 6), today.AddDate(0, 0, 6)},
		{"water_heater_flush", "Water heater flush", "Utility", "ok", "", today.AddDate(-1, 1, 8), today.AddDate(0, 1, 8)},
	} {
		tasks[t.id] = t
	}

	set := func(t task) {
		fake.SetState("sensor."+t.id, t.status, map[string]any{
			"friendly_name": t.name, "room": t.room, "how": t.how, "next_due": t.next.Format(time.DateOnly),
		})
		fake.SetState("input_datetime."+t.id+"_last_done", t.last.Format(time.DateOnly), nil)
	}
	for _, t := range tasks {
		set(t)
	}

	logged := func(name string, d time.Time) map[string]any {
		return map[string]any{"summary": name + " · " + d.Format("2 Jan 2006"), "due": d.Format(time.DateOnly), "status": "completed"}
	}
	log := []map[string]any{
		logged("Water heater flush", tasks["water_heater_flush"].last),
		logged("Washer clean", tasks["washer_clean"].last),
		logged("Dryer lint housing", tasks["dryer_lint_housing"].last),
	}
	fake.SetTodo("todo.maintenance_log", log)

	var mu sync.Mutex
	fake.OnCall(func(c hasstest.Call) {
		mu.Lock()
		defer mu.Unlock()

		t, ok := tasks[strings.TrimSuffix(c.Service, "_done")]
		if !ok {
			return
		}
		d := today
		if s, _ := c.Data["date"].(string); s != "" {
			if parsed, err := time.ParseInLocation(time.DateOnly, s, today.Location()); err == nil {
				d = parsed
			}
		}
		if d.After(t.last) {
			t.last, t.status = d, "ok"
			t.next = d.AddDate(0, 1, 0)
			tasks[t.id] = t
			set(t)
		}
		log = append([]map[string]any{logged(t.name, d)}, log...)
		fake.SetTodo("todo.maintenance_log", log)
	})
}

func row(t time.Time, change float64) map[string]any {
	return map[string]any{"start": float64(t.UnixMilli()), "end": float64(t.Add(time.Hour).UnixMilli()), "change": change}
}
