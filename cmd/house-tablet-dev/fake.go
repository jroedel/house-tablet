package main

import (
	"math"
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
  "heating": ["sensor.example_heating"],
  "cooling": ["sensor.example_cooling"],
  "outdoor": "sensor.example_outdoor_temperature"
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

	// Water, a year and a month of it, hour by hour: a quiet night, a
	// morning, an evening, a little less in winter; the irrigation at dawn
	// three days a week, more in summer. Heating at dawn on cold days,
	// cooling in the afternoon on hot ones.
	// Outdoor temperature with the seasons and the day.
	indoor := []float64{1, 0, 0, 0, 0, 2, 14, 22, 16, 9, 6, 8, 11, 7, 5, 6, 9, 14, 19, 15, 10, 7, 4, 2}
	var water, irrigation, heat, cool, outdoor []map[string]any
	upTo := now.Add(-2 * time.Hour).Truncate(time.Hour) // the meter is late
	for t := time.Date(now.Year()-1, now.Month()-1, 1, 0, 0, 0, 0, loc); t.Before(now); t = t.Add(time.Hour) {
		season := math.Cos(float64(t.YearDay()-200) / 365 * 2 * math.Pi) // 1 in July, -1 in January
		temp := 58 + 22*season + 8*math.Sin(float64(t.Hour()-9)/24*2*math.Pi)
		outdoor = append(outdoor, map[string]any{"start": float64(t.UnixMilli()), "mean": temp})

		if t.Before(upTo) {
			in := indoor[t.Hour()] * (1.15 - 0.05*float64(t.Day()%3))
			var irr float64
			if (t.Hour() == 5 || t.Hour() == 6) && t.Weekday()%2 == 0 {
				irr = 35 + 25*season
			}
			water = append(water, row(t, in+irr))
			if irr > 0 {
				irrigation = append(irrigation, row(t, irr))
			}
		}
		if temp < 50 && t.Hour() >= 5 && t.Hour() < 8 {
			heat = append(heat, map[string]any{"start": float64(t.UnixMilli()), "end": float64(t.Add(time.Hour).UnixMilli()), "mean": 0.6})
		}
		if temp > 80 && t.Hour() >= 13 && t.Hour() < 19 {
			cool = append(cool, map[string]any{"start": float64(t.UnixMilli()), "end": float64(t.Add(time.Hour).UnixMilli()), "mean": 0.7})
		}
	}
	fake.SetStatistics("sensor.example_water_meter", water)
	fake.SetStatistics("sensor.example_irrigation", irrigation)
	fake.SetStatistics("sensor.example_heating", heat)
	fake.SetStatistics("sensor.example_cooling", cool)
	fake.SetStatistics("sensor.example_outdoor_temperature", outdoor)

	exampleTasks(fake, today)
	exampleAlerts(fake, now)
}

// exampleAlerts is the invented house's alerts, as the mockup draws them:
// a freeze forecast on, an update worth knowing, a thermostat that stopped
// answering on Thursday and answers again, and the drain pan, dry until
// -urgent says otherwise.
func exampleAlerts(fake *hasstest.Server, now time.Time) {
	alert := func(id, state, severity, title, check, cleared string) {
		fake.SetState(id, state, map[string]any{"severity": severity, "title": title, "check": check, "cleared": cleared})
		fake.SetLabels(id, "alert")
	}

	alert("binary_sensor.example_freeze", "on", "attention", "Freeze likely Tuesday night",
		"A low of 30° is forecast. Drip a faucet at the far end of the house, and cover the hose bibs on Tuesday afternoon.", "")
	alert("binary_sensor.example_update", "on", "info", "Home Assistant updated last night", "", "")
	alert("binary_sensor.example_thermostat", "off", "attention", "The upstairs thermostat stopped answering",
		"Its condensate float switch may have shut it off; check its power.", "it answers again")
	fake.SetHistory("binary_sensor.example_thermostat", []hasstest.HistoryState{
		{State: "off", At: now.Add(-5 * 24 * time.Hour)},
		{State: "on", At: now.Add(-44 * time.Hour)},
		{State: "off", At: now.Add(-42 * time.Hour)},
	})
	drainPan(fake, "off")
}

// drainPan sets the invented drain-pan leak sensor: Urgent when on.
func drainPan(fake *hasstest.Server, state string) {
	fake.SetState("binary_sensor.example_drain_pan", state, map[string]any{
		"severity": "urgent", "title": "Water at the air handler",
		"check": "Check the drain pan in the attic now.", "cleared": "the drain pan is dry",
	})
	fake.SetLabels("binary_sensor.example_drain_pan", "alert")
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
