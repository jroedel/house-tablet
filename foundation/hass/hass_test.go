package hass_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/foundation/hass"
	"github.com/jroedel/house-tablet/foundation/hass/hasstest"
)

func TestWebsocketURL(t *testing.T) {
	cases := map[string]string{
		"http://192.0.2.10:8123":   "ws://192.0.2.10:8123/api/websocket",
		"http://192.0.2.10:8123/":  "ws://192.0.2.10:8123/api/websocket",
		"https://ha.example.test":  "wss://ha.example.test/api/websocket",
		"http://192.0.2.10/prefix": "ws://192.0.2.10/prefix/api/websocket",
	}
	for in, want := range cases {
		got, err := hass.WebsocketURL(in)
		if err != nil || got != want {
			t.Errorf("WebsocketURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	if _, err := hass.WebsocketURL("ftp://192.0.2.10"); err == nil {
		t.Error("an ftp:// address was taken")
	}
}

func TestSignIn(t *testing.T) {
	fake := hasstest.New("good-token")
	defer fake.Close()

	c, err := hass.Dial(t.Context(), fake.URL, "good-token")
	if err != nil {
		t.Fatalf("signing in with the right token: %v", err)
	}
	defer c.Close()

	if c.Version == "" {
		t.Error("no Home Assistant version after signing in")
	}

	if _, err := hass.Dial(t.Context(), fake.URL, "wrong-token"); !errors.Is(err, hass.ErrAuth) {
		t.Errorf("a wrong token: %v; want ErrAuth", err)
	}
}

func TestUnreachable(t *testing.T) {
	fake := hasstest.New("t")
	url := fake.URL
	fake.Close()

	_, err := hass.Dial(t.Context(), url, "t")
	if err == nil || errors.Is(err, hass.ErrAuth) {
		t.Errorf("a server that isn't there: %v; want a network error, not ErrAuth", err)
	}
}

func TestCommand(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	fake.SetState("sensor.example", "12", map[string]any{"unit_of_measurement": "gal"})

	c, err := hass.Dial(t.Context(), fake.URL, "t")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	raw, err := c.Command(t.Context(), map[string]any{"type": "get_states"})
	if err != nil {
		t.Fatalf("get_states: %v", err)
	}

	var states []struct {
		EntityID string `json:"entity_id"`
		State    string `json:"state"`
	}
	if err := json.Unmarshal(raw, &states); err != nil || len(states) != 1 || states[0].State != "12" {
		t.Errorf("get_states = %s, %v", raw, err)
	}

	_, err = c.Command(t.Context(), map[string]any{"type": "call_service", "domain": "light", "service": "turn_on"})
	herr, ok := errors.AsType[*hass.Error](err)
	if !ok || herr.Code != "unauthorized" {
		t.Errorf("a service the tablet may not call: %v; want the fake's unauthorized", err)
	}
}

func TestSubscribe(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	fake.SetState("sensor.a", "1", nil)

	c, err := hass.Dial(t.Context(), fake.URL, "t")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	events, err := c.Subscribe(t.Context(), map[string]any{"type": "subscribe_entities"})
	if err != nil {
		t.Fatalf("subscribe_entities: %v", err)
	}

	first := next(t, events)
	if _, ok := first["a"]; !ok {
		t.Fatalf("the first event isn't every entity (a): %v", first)
	}

	fake.SetState("sensor.a", "2", nil)
	change := next(t, events)
	if _, ok := change["c"]; !ok {
		t.Fatalf("a change didn't come as c: %v", change)
	}
}

func TestDropped(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()

	c, err := hass.Dial(t.Context(), fake.URL, "t")
	if err != nil {
		t.Fatal(err)
	}

	events, err := c.Subscribe(t.Context(), map[string]any{"type": "subscribe_entities"})
	if err != nil {
		t.Fatal(err)
	}
	next(t, events)

	fake.Drop()

	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the connection didn't end when Home Assistant dropped it")
	}

	if c.Err() == nil {
		t.Error("Err is nil after the connection ended")
	}
	if _, open := <-events; open {
		t.Error("the subscription's channel is still open")
	}
	if _, err := c.Command(t.Context(), map[string]any{"type": "get_states"}); err == nil {
		t.Error("a command on an ended connection succeeded")
	}
}

func next(t *testing.T, events <-chan json.RawMessage) map[string]json.RawMessage {
	t.Helper()

	select {
	case raw, ok := <-events:
		if !ok {
			t.Fatal("the subscription ended")
		}
		var ev map[string]json.RawMessage
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatal(err)
		}
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
	return nil
}
