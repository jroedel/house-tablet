package main

import (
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
}

func row(t time.Time, change float64) map[string]any {
	return map[string]any{"start": float64(t.UnixMilli()), "end": float64(t.Add(time.Hour).UnixMilli()), "change": change}
}
