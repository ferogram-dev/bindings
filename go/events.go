package ferogram

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
)

// Update is one update from Telegram. Raw is the complete JSON object.
type Update struct {
	Type   string
	Raw    json.RawMessage
	client *Client
}

// Decode unmarshals the update into v.
func (u Update) Decode(v any) error { return json.Unmarshal(u.Raw, v) }

// Message returns the update as a message when its type is new_message or message_edited.
func (u Update) Message() (*Message, bool) {
	if u.Type != "new_message" && u.Type != "message_edited" {
		return nil, false
	}
	var m Message
	if err := json.Unmarshal(u.Raw, &m); err != nil {
		return nil, false
	}
	m.client = u.client
	return &m, true
}

// CallbackQuery returns the update as a button press when its type is callback_query.
func (u Update) CallbackQuery() (*CallbackQuery, bool) {
	if u.Type != "callback_query" {
		return nil, false
	}
	var q CallbackQuery
	if err := json.Unmarshal(u.Raw, &q); err != nil {
		return nil, false
	}
	q.client = u.client
	return &q, true
}

func parseUpdate(data []byte) (Update, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Update{}, fmt.Errorf("ferogram: bad update json: %w", err)
	}
	return Update{Type: head.Type, Raw: json.RawMessage(data)}, nil
}

// Message is an incoming or outgoing message. Raw holds the full TL message
// with media, entities and buttons.
type Message struct {
	Type     string          `json:"type"`
	ID       int32           `json:"id"`
	ChatID   int64           `json:"chat_id"`
	ChatType string          `json:"chat_type"` // private, group, channel or unknown
	SenderID int64           `json:"sender_id"` // 0 when the message has no sender
	Text     string          `json:"text"`
	Date     int64           `json:"date"`
	Outgoing bool            `json:"outgoing"`
	Raw      json.RawMessage `json:"raw"`

	client *Client
}

// Reply sends text in the same chat as a reply to m.
func (m *Message) Reply(ctx context.Context, text string, opts *SendOptions) (*Message, error) {
	o := SendOptions{}
	if opts != nil {
		o = *opts
	}
	o.ReplyTo = m.ID
	return m.client.SendMessage(ctx, m.ChatID, text, &o)
}

// Respond sends text in the same chat without replying.
func (m *Message) Respond(ctx context.Context, text string, opts *SendOptions) (*Message, error) {
	return m.client.SendMessage(ctx, m.ChatID, text, opts)
}

func (m *Message) Edit(ctx context.Context, text string, opts *SendOptions) error {
	return m.client.EditMessage(ctx, m.ChatID, m.ID, text, opts)
}

func (m *Message) Delete(ctx context.Context, revoke bool) error {
	return m.client.DeleteMessages(ctx, m.ChatID, []int32{m.ID}, revoke)
}

// ForwardTo forwards m to another chat.
func (m *Message) ForwardTo(ctx context.Context, peer any, opts *ForwardOptions) ([]*Message, error) {
	return m.client.ForwardMessages(ctx, peer, m.ChatID, []int32{m.ID}, opts)
}

// BinaryData is how the library delivers byte strings inside updates.
type BinaryData struct {
	Base64 string  `json:"base64"`
	Text   *string `json:"text"`
}

// CallbackQuery is a press on an inline button.
type CallbackQuery struct {
	QueryID   int64       `json:"query_id"`
	UserID    int64       `json:"user_id"`
	ChatID    int64       `json:"chat_id"`
	MessageID int32       `json:"message_id"`
	RawData   *BinaryData `json:"data"`

	client *Client
}

// Data returns the button's callback data as a string.
func (q *CallbackQuery) Data() string {
	if q.RawData == nil {
		return ""
	}
	if q.RawData.Text != nil {
		return *q.RawData.Text
	}
	b, _ := base64.StdEncoding.DecodeString(q.RawData.Base64)
	return string(b)
}

func (q *CallbackQuery) Answer(ctx context.Context, text string, alert bool) error {
	return q.client.AnswerCallback(ctx, q.QueryID, text, alert)
}

// Edit replaces the text of the message the button is attached to.
func (q *CallbackQuery) Edit(ctx context.Context, text string, opts *SendOptions) error {
	return q.client.EditMessage(ctx, q.ChatID, q.MessageID, text, opts)
}

type MessageHandler func(ctx context.Context, m *Message)

type msgHandler struct {
	command string // empty matches every message
	filters []Filter
	fn      MessageHandler
}

func (h msgHandler) matches(m *Message) bool {
	return (h.command == "" || matchCommand(m.Text, h.command)) && passes(h.filters, m)
}

// OnMessage registers a handler for every new message, including your own
// outgoing ones unless you pass Incoming(). Register handlers before calling Run.
func (c *Client) OnMessage(h MessageHandler, filters ...Filter) {
	c.msgHandlers = append(c.msgHandlers, msgHandler{filters: filters, fn: h})
}

// OnCommand registers a handler for messages that start with /name or /name@bot.
func (c *Client) OnCommand(name string, h MessageHandler, filters ...Filter) {
	c.msgHandlers = append(c.msgHandlers,
		msgHandler{command: strings.TrimPrefix(name, "/"), filters: filters, fn: h})
}

// OnEdited registers a handler for edited messages.
func (c *Client) OnEdited(h MessageHandler, filters ...Filter) {
	c.editHandlers = append(c.editHandlers, msgHandler{filters: filters, fn: h})
}

func (c *Client) OnCallback(h func(ctx context.Context, q *CallbackQuery)) {
	c.cbHandlers = append(c.cbHandlers, h)
}

// OnCallbackData registers a handler for presses of buttons whose data is exactly data.
func (c *Client) OnCallbackData(data string, h func(ctx context.Context, q *CallbackQuery)) {
	c.cbHandlers = append(c.cbHandlers, func(ctx context.Context, q *CallbackQuery) {
		if q.Data() == data {
			h(ctx, q)
		}
	})
}

// OnUpdate registers a handler for any update type, such as "message_edited" or "raw".
func (c *Client) OnUpdate(typ string, h func(ctx context.Context, u Update)) {
	if c.typeHandlers == nil {
		c.typeHandlers = map[string][]func(context.Context, Update){}
	}
	c.typeHandlers[typ] = append(c.typeHandlers[typ], h)
}

// matchCommand reports whether text is the command name, with optional arguments or a bot suffix.
func matchCommand(text, name string) bool {
	if !strings.HasPrefix(text, "/") {
		return false
	}
	word := text[1:]
	if i := strings.IndexAny(word, " \n\t"); i >= 0 {
		word = word[:i]
	}
	if i := strings.IndexByte(word, '@'); i >= 0 {
		word = word[:i]
	}
	return strings.EqualFold(word, name)
}

// UpdateStream returns a channel of updates. It closes when ctx ends or the
// client is closed. Use it instead of Run when you want your own loop.
func (c *Client) UpdateStream(ctx context.Context) <-chan Update {
	ch := make(chan Update)
	go func() {
		defer close(ch)
		_ = c.pump(ctx, func(u Update) {
			select {
			case ch <- u:
			case <-ctx.Done():
			}
		})
	}()
	return ch
}

func (c *Client) pump(ctx context.Context, emit func(Update)) error {
	for ctx.Err() == nil {
		data, ok, err := c.nextUpdate(pollInterval)
		if err != nil {
			if errors.Is(err, ErrClosed) {
				return nil
			}
			return err
		}
		if !ok {
			continue
		}
		u, err := parseUpdate(data)
		if err != nil {
			c.report(err)
			continue
		}
		u.client = c
		emit(u)
	}
	return ctx.Err()
}

func (c *Client) report(err error) {
	if c.OnError != nil {
		c.OnError(err)
		return
	}
	log.Printf("ferogram: %v", err)
}

func (c *Client) safely(f func()) {
	defer func() {
		if r := recover(); r != nil {
			c.report(fmt.Errorf("handler panic: %v", r))
		}
	}()
	f()
}

func (c *Client) run(f func()) {
	if c.Concurrent {
		go c.safely(f)
		return
	}
	c.safely(f)
}

func (c *Client) dispatch(ctx context.Context, u Update) {
	for _, h := range c.typeHandlers[u.Type] {
		h := h
		c.run(func() { h(ctx, u) })
	}
	switch u.Type {
	case "new_message", "message_edited":
		m, ok := u.Message()
		if !ok {
			return
		}
		handlers := c.msgHandlers
		if u.Type == "message_edited" {
			handlers = c.editHandlers
		}
		for _, h := range handlers {
			if !h.matches(m) {
				continue
			}
			h := h
			c.run(func() { h.fn(ctx, m) })
		}
	case "callback_query":
		q, ok := u.CallbackQuery()
		if !ok {
			return
		}
		for _, h := range c.cbHandlers {
			h := h
			c.run(func() { h(ctx, q) })
		}
	}
}

// Run delivers updates to the registered handlers until ctx ends, the client
// is closed or the update stream fails. It returns ctx.Err() when the context
// ends and nil when the client was closed.
func (c *Client) Run(ctx context.Context) error {
	return c.pump(ctx, func(u Update) { c.dispatch(ctx, u) })
}
