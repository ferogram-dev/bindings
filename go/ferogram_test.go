package ferogram_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ferogram-dev/bindings/go"
)

// These tests run against the real native library and need no Telegram account.

func newClient(t *testing.T, cfg ferogram.Config) *ferogram.Client {
	t.Helper()
	if cfg.APIID == 0 {
		cfg.APIID = 12345
		cfg.APIHash = "abcdef"
	}
	c, err := ferogram.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestVersion(t *testing.T) {
	if ferogram.ABIVersion() != 1 {
		t.Fatalf("abi = %d", ferogram.ABIVersion())
	}
	if ferogram.Version() == "" {
		t.Fatal("empty version")
	}
}

func TestBadConfig(t *testing.T) {
	_, err := ferogram.New(ferogram.Config{})
	if !errors.Is(err, ferogram.ErrInvalidArg) {
		t.Fatalf("want ErrInvalidArg, got %v", err)
	}
	var e *ferogram.Error
	if !errors.As(err, &e) || !strings.Contains(e.Message, "api_id") {
		t.Fatalf("message should mention api_id: %v", err)
	}
}

// If this fails the checked-in api_gen.go is older than the library.
func TestGeneratedFileMatchesLibrary(t *testing.T) {
	c := newClient(t, ferogram.Config{})
	info, err := c.TLInfo(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if info.Layer != ferogram.Layer || info.Functions != ferogram.FunctionCount {
		t.Fatalf("library has layer %d / %d functions, api_gen.go has %d / %d; rerun generate.py",
			info.Layer, info.Functions, ferogram.Layer, ferogram.FunctionCount)
	}
}

func TestDescribe(t *testing.T) {
	c := newClient(t, ferogram.Config{})
	raw, err := c.TLDescribe(ctx(t), "messages.sendMessage")
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Name    string `json:"name"`
		Returns string `json:"returns"`
		Params  []struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if d.Name != "messages.sendMessage" || d.Returns != "Updates" || len(d.Params) < 5 {
		t.Fatalf("unexpected description: %+v", d)
	}
	_, err = c.TLDescribe(ctx(t), "messages.noSuchThing")
	if !errors.Is(err, ferogram.ErrUnknownMethod) {
		t.Fatalf("want ErrUnknownMethod, got %v", err)
	}
}

func TestNotConnected(t *testing.T) {
	c := newClient(t, ferogram.Config{})
	_, err := c.Users.GetUsers(ctx(t), ferogram.UsersGetUsersParams{ID: []any{"inputUserSelf"}})
	if !errors.Is(err, ferogram.ErrNotConnected) {
		t.Fatalf("want ErrNotConnected, got %v", err)
	}
	if _, err := c.GetMe(ctx(t)); !errors.Is(err, ferogram.ErrNotConnected) {
		t.Fatalf("GetMe: want ErrNotConnected, got %v", err)
	}
}

func TestClosedClient(t *testing.T) {
	c := newClient(t, ferogram.Config{})
	c.Close()
	c.Close() // second close is a no-op
	_, err := c.Call(ctx(t), "tl_info", nil)
	if !errors.Is(err, ferogram.ErrClosed) {
		t.Fatalf("want ErrClosed, got %v", err)
	}
}

func TestEncodeDecode(t *testing.T) {
	c := newClient(t, ferogram.Config{})
	req, err := ferogram.TLEncode(map[string]any{
		"_":  "users.getUsers",
		"id": []any{"inputUserSelf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var fn, ctor struct {
		ID string `json:"id"`
	}
	for name, dst := range map[string]*struct {
		ID string `json:"id"`
	}{"users.getUsers": &fn, "inputUserSelf": &ctor} {
		raw, err := c.TLDescribe(ctx(t), name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatal(err)
		}
	}
	// function id, vector id, one element, constructor id
	want := &bytes.Buffer{}
	for _, h := range []string{fn.ID, "1cb5c415"} {
		var v uint32
		mustHex(t, h, &v)
		binary.Write(want, binary.LittleEndian, v)
	}
	binary.Write(want, binary.LittleEndian, int32(1))
	var cv uint32
	mustHex(t, ctor.ID, &cv)
	binary.Write(want, binary.LittleEndian, cv)
	if !bytes.Equal(req, want.Bytes()) {
		t.Fatalf("encoded request\n got %x\nwant %x", req, want.Bytes())
	}

	// A Vector<User> reply holding one userEmpty with id 4242.
	var empty struct {
		ID string `json:"id"`
	}
	raw, _ := c.TLDescribe(ctx(t), "userEmpty")
	json.Unmarshal(raw, &empty)
	reply := &bytes.Buffer{}
	var ev, uv uint32 = 0x1cb5c415, 0
	mustHex(t, empty.ID, &uv)
	binary.Write(reply, binary.LittleEndian, ev)
	binary.Write(reply, binary.LittleEndian, int32(1))
	binary.Write(reply, binary.LittleEndian, uv)
	binary.Write(reply, binary.LittleEndian, int64(4242))
	out, err := ferogram.TLDecode("users.getUsers", reply.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var users []ferogram.Object
	if err := json.Unmarshal(out, &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0]["_"] != "userEmpty" || users[0]["id"] != float64(4242) {
		t.Fatalf("decoded %s", out)
	}

	_, err = ferogram.TLDecode("users.getUsers", []byte{1, 2, 3, 4})
	if !errors.Is(err, ferogram.ErrDeserialize) {
		t.Fatalf("want ErrDeserialize, got %v", err)
	}
	_, err = ferogram.TLEncode(map[string]any{"_": "messages.getHistory"})
	if !errors.Is(err, ferogram.ErrInvalidArg) {
		t.Fatalf("missing params should be ErrInvalidArg, got %v", err)
	}
}

func mustHex(t *testing.T, s string, v *uint32) {
	t.Helper()
	var n uint64
	for _, r := range s {
		d := strings.IndexRune("0123456789abcdef", r)
		if d < 0 {
			t.Fatalf("bad hex %q", s)
		}
		n = n<<4 | uint64(d)
	}
	*v = uint32(n)
}

func TestGeneratedParamsJSON(t *testing.T) {
	b, _ := json.Marshal(ferogram.MessagesSendMessageParams{Peer: "@someone", Message: "hi", Silent: true})
	got := string(b)
	for _, want := range []string{`"peer":"@someone"`, `"message":"hi"`, `"silent":true`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s missing %s", got, want)
		}
	}
	for _, absent := range []string{"reply_to", "schedule_date", "no_webpage", "entities"} {
		if strings.Contains(got, absent) {
			t.Errorf("%s should not contain %s", got, absent)
		}
	}
	b, _ = json.Marshal(ferogram.MessagesSendMessageParams{Peer: "me", Message: "x", ScheduleDate: ferogram.Ptr(int32(99))})
	if !strings.Contains(string(b), `"schedule_date":99`) {
		t.Errorf("optional pointer not sent: %s", b)
	}
	b, _ = json.Marshal(ferogram.MessagesGetHistoryParams{Peer: 5, Limit: 3})
	if !strings.Contains(string(b), `"offset_id":0`) || !strings.Contains(string(b), `"limit":3`) {
		t.Errorf("zero-default fields should always be sent: %s", b)
	}
}

func TestEncodeNamesMissingParam(t *testing.T) {
	_, err := ferogram.TLEncode(ferogram.Object{"_": "messages.getHistory", "limit": 1})
	if err == nil || !strings.Contains(err.Error(), "peer") {
		t.Fatalf("want an error naming peer, got %v", err)
	}
}

// Connect against a server that accepts and never answers: the context must win.
func TestConnectHonoursContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	c := newClient(t, ferogram.Config{APIID: 1, APIHash: "x", DCAddr: ln.Addr().String()})
	cx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = c.Connect(cx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want DeadlineExceeded, got %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("Connect took %v", time.Since(start))
	}
	done := make(chan struct{})
	go func() { c.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close hung with a connect in flight")
	}
}

func TestUpdateStreamEndsOnClose(t *testing.T) {
	c := newClient(t, ferogram.Config{})
	cx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := c.UpdateStream(cx)
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("unexpected update")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not end for a client that is not connected")
	}
}

func TestConcurrentCalls(t *testing.T) {
	c := newClient(t, ferogram.Config{})
	errs := make(chan error, 200)
	for i := 0; i < 200; i++ {
		go func() {
			info, err := c.TLInfo(ctx(t))
			if err == nil && info.Layer != ferogram.Layer {
				err = errors.New("wrong layer")
			}
			errs <- err
		}()
	}
	for i := 0; i < 200; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}
