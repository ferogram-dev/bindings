package ferogram

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

type recorded struct {
	method string
	args   map[string]any
}

// fake returns a client whose calls go to handler instead of the native library.
func fake(handler func(method string, args map[string]any) (any, error)) (*Client, *[]recorded) {
	c := &Client{}
	var calls []recorded
	c.connectFn = func(context.Context) error { return nil }
	c.caller = func(_ context.Context, method string, body []byte) (json.RawMessage, error) {
		var args map[string]any
		if err := json.Unmarshal(body, &args); err != nil {
			return nil, err
		}
		calls = append(calls, recorded{method, args})
		v, err := handler(method, args)
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
	return c, &calls
}

func methods(calls []recorded) []string {
	var out []string
	for _, c := range calls {
		out = append(out, c.method)
	}
	return out
}

func answers(values ...string) Prompter {
	i := 0
	return func(context.Context) (string, error) {
		if i >= len(values) {
			return "", errors.New("out of scripted answers")
		}
		i++
		return values[i-1], nil
	}
}

var authErr = &Error{Code: -9, Message: "wrong"}

func TestFloodWait(t *testing.T) {
	e := &Error{Code: -3, RPCCode: 420, Message: "RPC 420: FLOOD_WAIT (value: 30)"}
	if n, ok := e.FloodWait(); !ok || n != 30 {
		t.Fatalf("got %d %v", n, ok)
	}
	if _, ok := (&Error{Message: "RPC 400: PEER_ID_INVALID"}).FloodWait(); ok {
		t.Fatal("not a flood wait")
	}
}

func TestLoginHelpers(t *testing.T) {
	ctx := context.Background()
	c, calls := fake(func(method string, args map[string]any) (any, error) {
		switch method {
		case "resend_code", "sign_in":
			return map[string]any{"status": "code_required", "phone": "+1", "phone_code_hash": "h"}, nil
		case "qr_login":
			return map[string]any{"url": "tg://login?token=abc", "expires": 1700000000}, nil
		case "qr_check":
			return map[string]any{"status": "pending"}, nil
		}
		return nil, errors.New("unexpected " + method)
	})
	if r, err := c.ResendCode(ctx, "sms"); err != nil || r.PhoneCodeHash != "h" {
		t.Fatalf("resend: %v %v", r, err)
	}
	if _, err := c.SignInWith(ctx, "+1", "h", "123"); err != nil {
		t.Fatal(err)
	}
	tok, err := c.QRLogin(ctx)
	if err != nil || tok.URL != "tg://login?token=abc" || tok.Expires != 1700000000 {
		t.Fatalf("qr: %v %v", tok, err)
	}
	if r, err := c.QRCheck(ctx); err != nil || r.Status != StatusPending {
		t.Fatalf("check: %v %v", r, err)
	}
	if (*calls)[0].args["reason"] != "sms" {
		t.Fatalf("reason missing: %v", (*calls)[0].args)
	}
	want := map[string]any{"phone": "+1", "phone_code_hash": "h", "code": "123"}
	if !reflect.DeepEqual((*calls)[1].args, want) {
		t.Fatalf("stateless sign_in args: %v", (*calls)[1].args)
	}
}

func TestStartBot(t *testing.T) {
	c, calls := fake(func(method string, args map[string]any) (any, error) {
		switch method {
		case "is_authorized":
			return map[string]any{"authorized": false}, nil
		case "bot_sign_in":
			return map[string]any{"status": "ok", "name": "B"}, nil
		case "get_me":
			return map[string]any{"id": 5, "first_name": "B", "bot": true}, nil
		}
		return nil, errors.New("unexpected " + method)
	})
	me, err := c.Start(context.Background(), StartOptions{BotToken: "1:x"})
	if err != nil || !me.Bot || me.ID != 5 {
		t.Fatalf("start: %v %v", me, err)
	}
	if got := methods(*calls); !reflect.DeepEqual(got, []string{"is_authorized", "bot_sign_in", "get_me"}) {
		t.Fatalf("calls: %v", got)
	}
}

func TestStartAlreadyAuthorized(t *testing.T) {
	c, calls := fake(func(method string, args map[string]any) (any, error) {
		if method == "is_authorized" {
			return map[string]any{"authorized": true}, nil
		}
		return map[string]any{"id": 1}, nil
	})
	if _, err := c.Start(context.Background(), StartOptions{BotToken: "ignored"}); err != nil {
		t.Fatal(err)
	}
	if got := methods(*calls); !reflect.DeepEqual(got, []string{"is_authorized", "get_me"}) {
		t.Fatalf("calls: %v", got)
	}
}

func TestStartUserWithResendWrongCodeAndPassword(t *testing.T) {
	codes := 0
	c, calls := fake(func(method string, args map[string]any) (any, error) {
		switch method {
		case "is_authorized":
			return map[string]any{"authorized": false}, nil
		case "request_login_code", "resend_code":
			return map[string]any{"status": "code_required", "phone": "+1", "phone_code_hash": "h"}, nil
		case "sign_in":
			if codes++; codes == 1 {
				return nil, authErr
			}
			return map[string]any{"status": "password_required", "hint": "pet"}, nil
		case "check_password":
			if args["password"] != "good" {
				return nil, authErr
			}
			return map[string]any{"status": "ok", "name": "A"}, nil
		case "get_me":
			return map[string]any{"id": 9, "first_name": "A"}, nil
		}
		return nil, errors.New("unexpected " + method)
	})
	me, err := c.Start(context.Background(), StartOptions{
		Phone:    answers("+1555"),
		Code:     answers("r", "111", "222"),
		Password: answers("bad", "good"),
	})
	if err != nil || me.ID != 9 {
		t.Fatalf("start: %v %v", me, err)
	}
	want := []string{"is_authorized", "request_login_code", "resend_code", "sign_in", "sign_in",
		"check_password", "check_password", "get_me"}
	if got := methods(*calls); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls\n got %v\nwant %v", got, want)
	}
}

func TestStartGivesUpAfterAttempts(t *testing.T) {
	c, calls := fake(func(method string, args map[string]any) (any, error) {
		switch method {
		case "is_authorized":
			return map[string]any{"authorized": false}, nil
		case "request_login_code":
			return map[string]any{"status": "code_required"}, nil
		}
		return nil, authErr
	})
	_, err := c.Start(context.Background(), StartOptions{
		Phone: answers("+1"), Code: answers("1", "2", "3", "4"), Attempts: 3,
	})
	if !errors.Is(err, ErrAuth) {
		t.Fatalf("want ErrAuth, got %v", err)
	}
	signIns := 0
	for _, m := range methods(*calls) {
		if m == "sign_in" {
			signIns++
		}
	}
	if signIns != 3 {
		t.Fatalf("sign_in tried %d times", signIns)
	}
}

func TestStartQR(t *testing.T) {
	qrPollInterval = time.Millisecond
	defer func() { qrPollInterval = time.Second }()
	checks := 0
	c, _ := fake(func(method string, args map[string]any) (any, error) {
		switch method {
		case "is_authorized":
			return map[string]any{"authorized": false}, nil
		case "qr_login":
			return map[string]any{"url": "tg://login?token=t", "expires": 1}, nil
		case "qr_check":
			if checks++; checks < 3 {
				return map[string]any{"status": "pending"}, nil
			}
			return map[string]any{"status": "ok", "name": "A"}, nil
		}
		return map[string]any{"id": 2}, nil
	})
	var shown []string
	_, err := c.Start(context.Background(), StartOptions{
		QR: func(_ context.Context, url string) { shown = append(shown, url) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(shown, []string{"tg://login?token=t"}) {
		t.Fatalf("shown %v", shown)
	}
}

func TestStartHonoursContext(t *testing.T) {
	c, _ := fake(func(method string, args map[string]any) (any, error) {
		if method == "is_authorized" {
			return map[string]any{"authorized": false}, nil
		}
		return map[string]any{"status": "code_required"}, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	block := func(ctx context.Context) (string, error) {
		cancel()
		<-ctx.Done()
		return "", ctx.Err()
	}
	_, err := c.Start(ctx, StartOptions{Phone: answers("+1"), Code: block})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestFriendlyMethods(t *testing.T) {
	msg := map[string]any{"type": "message", "id": 4, "chat_id": 77, "text": "x"}
	c, calls := fake(func(method string, args map[string]any) (any, error) {
		switch method {
		case "send_file":
			return msg, nil
		case "forward_messages", "get_messages":
			return map[string]any{"messages": []any{msg, msg}}, nil
		case "get_history":
			return map[string]any{"messages": []any{msg}, "count": 12, "offset_id_offset": 3}, nil
		case "resolve_peer":
			return map[string]any{"kind": "user", "id": 77, "input": map[string]any{"_": "inputPeerUser"}}, nil
		}
		return nil, errors.New("unexpected " + method)
	})
	ctx := context.Background()

	m, err := c.SendFile(ctx, "@x", "/tmp/a.png", &FileOptions{
		SendOptions: SendOptions{Silent: true, ReplyTo: 3}, Caption: "hi", AsPhoto: true,
	})
	if err != nil || m.client != c {
		t.Fatalf("send_file: %v %v", m, err)
	}
	want := map[string]any{"peer": "@x", "path": "/tmp/a.png", "silent": true, "reply_to": 3.0,
		"caption": "hi", "as_photo": true}
	if !reflect.DeepEqual((*calls)[0].args, want) {
		t.Fatalf("send_file args: %v", (*calls)[0].args)
	}

	fw, err := c.ForwardMessages(ctx, "me", "@src", []int32{1, 2}, &ForwardOptions{DropAuthor: true})
	if err != nil || len(fw) != 2 || fw[0].client != c {
		t.Fatalf("forward: %v %v", fw, err)
	}
	if a := (*calls)[1].args; a["to"] != "me" || a["from"] != "@src" || a["drop_author"] != true {
		t.Fatalf("forward args: %v", a)
	}
	if _, err := m.ForwardTo(ctx, "@dest", nil); err != nil {
		t.Fatal(err)
	}
	if a := (*calls)[2].args; a["from"] != 77.0 || !reflect.DeepEqual(a["ids"], []any{4.0}) {
		t.Fatalf("ForwardTo args: %v", a)
	}

	h, err := c.GetHistory(ctx, "@x", 5, &HistoryOptions{OffsetID: 9})
	if err != nil || h.Count != 12 || h.OffsetIDOffset != 3 || len(h.Messages) != 1 || h.Messages[0].client != c {
		t.Fatalf("history: %+v %v", h, err)
	}
	if a := (*calls)[3].args; a["limit"] != 5.0 || a["offset_id"] != 9.0 {
		t.Fatalf("history args: %v", a)
	}

	got, err := c.GetMessages(ctx, "@x", []int32{1, 2})
	if err != nil || len(got) != 2 {
		t.Fatalf("get_messages: %v %v", got, err)
	}

	p, err := c.ResolvePeer(ctx, "@x")
	if err != nil || p.Kind != "user" || p.ID != 77 || p.Input["_"] != "inputPeerUser" {
		t.Fatalf("resolve: %+v %v", p, err)
	}
}

func TestButtonsAndOptionsJSON(t *testing.T) {
	b, _ := json.Marshal(SendOptions{NoForward: true, Buttons: [][]Button{{
		{Text: "a", Data: "d"}, {Text: "b", WebApp: "https://w"}, {Text: "c", CopyText: "txt"},
	}}})
	for _, want := range []string{`"noforwards":true`, `"web_app":"https://w"`, `"copy_text":"txt"`, `"data":"d"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s missing %s", b, want)
		}
	}
	if strings.Contains(string(b), `"url"`) {
		t.Errorf("empty url should be omitted: %s", b)
	}
}

func dispatchOne(c *Client, raw string) {
	u, _ := parseUpdate([]byte(raw))
	u.client = c
	c.dispatch(context.Background(), u)
}

func msgJSON(typ, text, chatType string, outgoing bool) string {
	b, _ := json.Marshal(map[string]any{"type": typ, "id": 5, "chat_id": 77, "chat_type": chatType,
		"sender_id": 77, "text": text, "date": 1, "outgoing": outgoing})
	return string(b)
}

func TestFilters(t *testing.T) {
	c, _ := fake(func(string, map[string]any) (any, error) { return nil, nil })
	var private, incomingHello, group, notPrivate []string
	c.OnMessage(func(_ context.Context, m *Message) { private = append(private, m.Text) }, Private())
	c.OnMessage(func(_ context.Context, m *Message) { incomingHello = append(incomingHello, m.Text) },
		Incoming(), Pattern(regexp.MustCompile(`^hel+o`)))
	c.OnCommand("go", func(_ context.Context, m *Message) { group = append(group, m.Text) }, Group())
	c.OnMessage(func(_ context.Context, m *Message) { notPrivate = append(notPrivate, m.Text) }, Not(Private()), From(77))

	dispatchOne(c, msgJSON("new_message", "hello", "private", false))
	dispatchOne(c, msgJSON("new_message", "hello", "group", true))
	dispatchOne(c, msgJSON("new_message", "/go now", "group", false))
	dispatchOne(c, msgJSON("new_message", "/go now", "private", false))

	if !reflect.DeepEqual(private, []string{"hello", "/go now"}) {
		t.Errorf("private: %v", private)
	}
	if !reflect.DeepEqual(incomingHello, []string{"hello"}) {
		t.Errorf("incoming hello: %v", incomingHello)
	}
	if !reflect.DeepEqual(group, []string{"/go now"}) {
		t.Errorf("group: %v", group)
	}
	if !reflect.DeepEqual(notPrivate, []string{"hello", "/go now"}) {
		t.Errorf("notPrivate: %v", notPrivate)
	}
}

func TestEditedAndCallbackData(t *testing.T) {
	c, _ := fake(func(string, map[string]any) (any, error) { return nil, nil })
	var edited, plain, yes, any_ []string
	c.OnEdited(func(_ context.Context, m *Message) { edited = append(edited, m.Text) })
	c.OnMessage(func(_ context.Context, m *Message) { plain = append(plain, m.Text) })
	c.OnCallbackData("y", func(_ context.Context, q *CallbackQuery) { yes = append(yes, q.Data()) })
	c.OnCallback(func(_ context.Context, q *CallbackQuery) { any_ = append(any_, q.Data()) })

	dispatchOne(c, msgJSON("message_edited", "new text", "private", false))
	dispatchOne(c, msgJSON("new_message", "fresh", "private", false))
	cb := func(d string) string {
		return `{"type":"callback_query","query_id":1,"data":{"base64":"","text":"` + d + `"}}`
	}
	dispatchOne(c, cb("y"))
	dispatchOne(c, cb("n"))

	if !reflect.DeepEqual(edited, []string{"new text"}) || !reflect.DeepEqual(plain, []string{"fresh"}) {
		t.Errorf("edited %v plain %v", edited, plain)
	}
	if !reflect.DeepEqual(yes, []string{"y"}) || !reflect.DeepEqual(any_, []string{"y", "n"}) {
		t.Errorf("yes %v any %v", yes, any_)
	}
}

func TestReplyQuotesAndRespondDoesNot(t *testing.T) {
	c, calls := fake(func(string, map[string]any) (any, error) {
		return map[string]any{"type": "message", "id": 9, "chat_id": 77}, nil
	})
	var seen *Message
	c.OnCommand("ping", func(ctx context.Context, m *Message) {
		seen = m
		m.Reply(ctx, "pong", &SendOptions{Silent: true})
		m.Respond(ctx, "again", nil)
	})
	dispatchOne(c, msgJSON("new_message", "/ping", "private", false))
	if seen == nil || len(*calls) != 2 {
		t.Fatalf("calls: %v", *calls)
	}
	if a := (*calls)[0].args; a["reply_to"] != 5.0 || a["peer"] != 77.0 || a["silent"] != true {
		t.Errorf("reply args: %v", a)
	}
	if _, quoted := (*calls)[1].args["reply_to"]; quoted {
		t.Errorf("respond must not quote: %v", (*calls)[1].args)
	}
}

func TestHandlerPanicIsReported(t *testing.T) {
	c, _ := fake(func(string, map[string]any) (any, error) { return nil, nil })
	var reported error
	c.OnError = func(err error) { reported = err }
	ran := false
	c.OnMessage(func(context.Context, *Message) { panic("boom") })
	c.OnMessage(func(context.Context, *Message) { ran = true })
	dispatchOne(c, msgJSON("new_message", "x", "private", false))
	if reported == nil || !strings.Contains(reported.Error(), "boom") || !ran {
		t.Fatalf("reported %v, second handler ran %v", reported, ran)
	}
}
