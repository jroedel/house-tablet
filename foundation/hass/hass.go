// Package hass speaks Home Assistant's websocket API: one connection,
// authenticated with a long-lived token, on which commands are sent and
// answered by id, and subscriptions deliver events under the id that opened
// them (https://developers.home-assistant.io/docs/api/websocket).
//
// It knows the protocol and nothing about any house: which entities to
// read, and what they mean, is business/sdk/house's. A connection that
// drops is not redialled here either; the caller decides how long to wait.
//
// The websocket itself is github.com/coder/websocket: the standard library
// has a websocket server in x/net but no maintained client, and this one is
// pure Go (the core is bound with gomobile and may use no cgo), small, and
// context-aware throughout.
package hass

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// ErrAuth is a token Home Assistant refused (auth_invalid): wrong, revoked,
// or its user removed. Not worth redialling quickly: it won't change by
// itself.
var ErrAuth = errors.New("home assistant refused the token")

// Error is a command Home Assistant answered with success false.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return "home assistant: " + e.Code + ": " + e.Message }

// readLimit is the largest message accepted. Home Assistant's answer to a
// subscription to every entity, or a month of hourly statistics, is far
// over the library's default of 32 KiB; 16 MiB is far over either.
const readLimit = 16 << 20

// Conn is one authenticated connection.
type Conn struct {
	ws      *websocket.Conn
	Version string // Home Assistant's version, as it said at sign-in

	writeMu sync.Mutex

	mu      sync.Mutex
	nextID  int
	pending map[int]chan message
	subs    map[int]chan json.RawMessage
	err     error

	done chan struct{}
}

type message struct {
	ID      int             `json:"id"`
	Type    string          `json:"type"`
	Success bool            `json:"success"`
	Result  json.RawMessage `json:"result"`
	Error   *Error          `json:"error"`
	Event   json.RawMessage `json:"event"`

	// At sign-in.
	HAVersion string `json:"ha_version"`
	Message   string `json:"message"`
}

// WebsocketURL is the API's address for a Home Assistant at base:
// http://host:8123 becomes ws://host:8123/api/websocket, https wss.
func WebsocketURL(base string) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return "", fmt.Errorf("home assistant's address: %w", err)
	}

	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("home assistant's address must be http:// or https://, not %q", u.Scheme)
	}

	u.Path += "/api/websocket"
	return u.String(), nil
}

// Dial connects to the Home Assistant at base and signs in with token. A
// refused token is ErrAuth; anything else is the network's or the server's.
// The connection lives until ctx ends, Close is called, or it drops; Done
// says when.
func Dial(ctx context.Context, base, token string) (*Conn, error) {
	addr, err := WebsocketURL(base)
	if err != nil {
		return nil, err
	}

	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	ws, _, err := websocket.Dial(dialCtx, addr, &websocket.DialOptions{HTTPClient: &http.Client{Timeout: 15 * time.Second}})
	if err != nil {
		return nil, fmt.Errorf("reaching home assistant: %w", err)
	}
	ws.SetReadLimit(readLimit)

	version, err := signIn(dialCtx, ws, token)
	if err != nil {
		ws.CloseNow()
		return nil, err
	}

	c := &Conn{
		ws:      ws,
		Version: version,
		nextID:  1,
		pending: map[int]chan message{},
		subs:    map[int]chan json.RawMessage{},
		done:    make(chan struct{}),
	}

	go c.read(ctx)

	return c, nil
}

func signIn(ctx context.Context, ws *websocket.Conn, token string) (string, error) {
	var hello message
	if err := readJSON(ctx, ws, &hello); err != nil {
		return "", fmt.Errorf("home assistant's greeting: %w", err)
	}
	if hello.Type != "auth_required" {
		return "", fmt.Errorf("home assistant greeted with %q, not auth_required", hello.Type)
	}

	if err := writeJSON(ctx, ws, map[string]string{"type": "auth", "access_token": token}); err != nil {
		return "", fmt.Errorf("signing in: %w", err)
	}

	var answer message
	if err := readJSON(ctx, ws, &answer); err != nil {
		return "", fmt.Errorf("signing in: %w", err)
	}

	switch answer.Type {
	case "auth_ok":
		return answer.HAVersion, nil
	case "auth_invalid":
		return "", ErrAuth
	default:
		return "", fmt.Errorf("signing in: home assistant answered %q", answer.Type)
	}
}

// read is the connection's one reader: it hands each answer to the command
// waiting for its id, and each event to its subscription.
func (c *Conn) read(ctx context.Context) {
	var err error
	defer func() {
		c.fail(err)

		// Only this goroutine sends on a subscription's channel, so only it
		// closes them, once it has stopped sending.
		c.mu.Lock()
		for id, ch := range c.subs {
			close(ch)
			delete(c.subs, id)
		}
		c.mu.Unlock()
	}()

	for {
		var m message
		if err = readJSON(ctx, c.ws, &m); err != nil {
			return
		}

		switch m.Type {
		case "result":
			c.mu.Lock()
			ch := c.pending[m.ID]
			delete(c.pending, m.ID)
			c.mu.Unlock()

			if ch != nil {
				ch <- m
			}

		case "event":
			c.mu.Lock()
			ch := c.subs[m.ID]
			c.mu.Unlock()

			if ch != nil {
				select {
				case ch <- m.Event:
				case <-c.done:
					return
				case <-ctx.Done():
					err = ctx.Err()
					return
				}
			}

		case "pong":
		}
	}
}

// fail ends the connection, once: it records why, closes the socket (which
// ends the reader) and closes Done, which every command waiting watches.
func (c *Conn) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.err != nil {
		return
	}
	if err == nil {
		err = errors.New("home assistant closed the connection")
	}
	c.err = err
	clear(c.pending)

	c.ws.CloseNow()
	close(c.done)
}

// Done is closed when the connection has ended; Err then says why.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err is why the connection ended, or nil while it lasts.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close ends the connection.
func (c *Conn) Close() {
	c.ws.Close(websocket.StatusNormalClosure, "")
	c.fail(errors.New("closed"))
}

// Command sends cmd, which must have a "type", and waits for its answer:
// the result on success, an *Error on failure.
func (c *Conn) Command(ctx context.Context, cmd map[string]any) (json.RawMessage, error) {
	id, ch, err := c.send(ctx, cmd, nil)
	if err != nil {
		return nil, err
	}

	return c.await(ctx, id, ch)
}

// Subscribe sends cmd, a subscription ("subscribe_entities",
// "weather/subscribe_forecast", ...), and once Home Assistant accepts it,
// returns the channel its events arrive on. The channel is closed when the
// connection ends. Read it promptly: the connection's reader waits for it.
func (c *Conn) Subscribe(ctx context.Context, cmd map[string]any) (<-chan json.RawMessage, error) {
	events := make(chan json.RawMessage, 16)

	id, ch, err := c.send(ctx, cmd, events)
	if err != nil {
		return nil, err
	}

	if _, err := c.await(ctx, id, ch); err != nil {
		c.mu.Lock()
		delete(c.subs, id)
		c.mu.Unlock()
		return nil, err
	}

	return events, nil
}

func (c *Conn) send(ctx context.Context, cmd map[string]any, events chan json.RawMessage) (int, chan message, error) {
	ch := make(chan message, 1)

	c.mu.Lock()
	if c.err != nil {
		err := c.err
		c.mu.Unlock()
		return 0, nil, err
	}
	id := c.nextID
	c.nextID++
	c.pending[id] = ch
	if events != nil {
		c.subs[id] = events
	}
	c.mu.Unlock()

	msg := make(map[string]any, len(cmd)+1)
	maps.Copy(msg, cmd)
	msg["id"] = id

	c.writeMu.Lock()
	err := writeJSON(ctx, c.ws, msg)
	c.writeMu.Unlock()

	if err != nil {
		c.fail(err)
		return 0, nil, err
	}

	return id, ch, nil
}

func (c *Conn) await(ctx context.Context, id int, ch chan message) (json.RawMessage, error) {
	select {
	case m := <-ch:
		if !m.Success {
			if m.Error != nil {
				return nil, m.Error
			}
			return nil, &Error{Code: "unknown", Message: "the command failed"}
		}
		return m.Result, nil

	case <-c.done:
		return nil, c.Err()

	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

func readJSON(ctx context.Context, ws *websocket.Conn, v any) error {
	_, data, err := ws.Read(ctx)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func writeJSON(ctx context.Context, ws *websocket.Conn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}

	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	return ws.Write(wctx, websocket.MessageText, data)
}
