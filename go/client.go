// Package ferogram is a Go binding for the ferogram C ABI (libferogram_ffi).
//
// Build with the native library on the linker path, for example
//
//	CGO_LDFLAGS="-L/path/to/target/dist" go build ./...
//
// and make sure the shared library can be found at run time (LD_LIBRARY_PATH
// on Linux, DYLD_LIBRARY_PATH on macOS, PATH on Windows).
package ferogram

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Object is a decoded TL object. Its constructor name is under the "_" key.
type Object = map[string]any

// Ptr returns a pointer to v, for the optional fields of generated parameter structs.
func Ptr[T any](v T) *T { return &v }

// Version returns the native library version string.
func Version() string { return libVersion() }

// ABIVersion returns the ABI version the loaded library reports.
func ABIVersion() uint32 { return abiVersion() }

// Init sizes the shared runtime. It is optional and must run before the first client is created.
func Init(workerThreads int) error { return nativeInit(uint32(workerThreads)) }

// Config is passed to the library when a client is created.
type Config struct {
	APIID               int32  `json:"api_id"`
	APIHash             string `json:"api_hash"`
	SessionPath         string `json:"session_path,omitempty"`
	SessionString       string `json:"session_string,omitempty"`
	CatchUp             *bool  `json:"catch_up,omitempty"`
	PFS                 *bool  `json:"pfs,omitempty"`
	DCAddr              string `json:"dc_addr,omitempty"`
	Socks5              string `json:"socks5,omitempty"`
	AllowIPv6           *bool  `json:"allow_ipv6,omitempty"`
	DeviceModel         string `json:"device_model,omitempty"`
	SystemVersion       string `json:"system_version,omitempty"`
	AppVersion          string `json:"app_version,omitempty"`
	LangCode            string `json:"lang_code,omitempty"`
	UpdateQueueCapacity int    `json:"update_queue_capacity,omitempty"`
}

// Client is one Telegram connection. It is safe for concurrent use.
//
// Every Telegram function is reachable through the namespace fields that the
// generator adds, for example client.Messages.GetHistory(ctx, params).
type Client struct {
	api

	mu     sync.RWMutex
	ptr    cclient
	closed bool
	once   sync.Once

	// Concurrent runs each handler in its own goroutine. By default handlers
	// run one at a time, in arrival order.
	Concurrent bool
	// OnError receives handler panics and undecodable updates. Without it they are dropped.
	OnError func(error)

	msgHandlers  []msgHandler
	editHandlers []msgHandler
	cbHandlers   []func(context.Context, *CallbackQuery)
	typeHandlers map[string][]func(context.Context, Update)

	// connectFn and caller replace the native paths in tests.
	connectFn func(ctx context.Context) error
	caller    func(ctx context.Context, method string, body []byte) (json.RawMessage, error)
}

// New creates a client. It does not connect; call Connect next.
func New(cfg Config) (*Client, error) {
	if v := abiVersion(); v != expectedABI {
		return nil, fmt.Errorf("ferogram: library ABI is %d, this binding needs %d", v, expectedABI)
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	p, err := nativeNew(string(b))
	if err != nil {
		return nil, err
	}
	c := &Client{ptr: p}
	c.api.init(c)
	return c, nil
}

// Close shuts the connection down and frees the native handle. Calls that are
// already running finish on their own; new calls return ErrClosed.
func (c *Client) Close() error {
	c.once.Do(func() {
		nativeShutdown(c.ptr)
		c.mu.Lock()
		c.closed = true
		nativeFree(c.ptr)
		c.ptr = nil
		c.mu.Unlock()
	})
	return nil
}

func (c *Client) start(f func(p cclient) (<-chan reply, error)) (<-chan reply, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, &Error{Code: ErrClosed.Code, Message: "client is closed"}
	}
	return f(c.ptr)
}

func await(ctx context.Context, ch <-chan reply) ([]byte, error) {
	select {
	case r := <-ch:
		if r.status < 0 {
			return nil, asyncError(r)
		}
		return r.data, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Connect opens the connection. If ctx ends first the attempt keeps running
// in the library and Connect returns ctx.Err().
func (c *Client) Connect(ctx context.Context) error {
	if c.connectFn != nil {
		return c.connectFn(ctx)
	}
	ch, err := c.start(nativeConnectAsync)
	if err != nil {
		return err
	}
	_, err = await(ctx, ch)
	return err
}

// Call runs a high-level method (send_message, get_me, ...) or any TL
// function by its TL name, and returns the JSON reply. args may be nil, a map
// or a struct.
func (c *Client) Call(ctx context.Context, method string, args any) (json.RawMessage, error) {
	body := []byte("{}")
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		body = b
	}
	if c.caller != nil {
		return c.caller(ctx, method, body)
	}
	ch, err := c.start(func(p cclient) (<-chan reply, error) {
		return nativeCallAsync(p, method, string(body))
	})
	if err != nil {
		return nil, err
	}
	return await(ctx, ch)
}

// CallInto is Call followed by a JSON decode into out. A nil out discards the reply.
func (c *Client) CallInto(ctx context.Context, method string, args any, out any) error {
	raw, err := c.Call(ctx, method, args)
	if err != nil || out == nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("ferogram: decoding %s reply: %w", method, err)
	}
	return nil
}

// Invoke sends a serialized TL function and returns the raw TL reply.
func (c *Client) Invoke(ctx context.Context, req []byte) ([]byte, error) {
	ch, err := c.start(func(p cclient) (<-chan reply, error) {
		return nativeInvokeAsync(p, req)
	})
	if err != nil {
		return nil, err
	}
	return await(ctx, ch)
}

// TLEncode turns {"_":"users.getUsers","id":[...]} (any value that marshals to
// that shape) into serialized TL, for use with Invoke.
func TLEncode(function any) ([]byte, error) {
	b, err := json.Marshal(function)
	if err != nil {
		return nil, err
	}
	return nativeTLEncode(b)
}

// TLDecode turns the raw reply of a TL function, such as "users.getUsers", into JSON.
func TLDecode(function string, data []byte) (json.RawMessage, error) {
	return nativeTLDecode(function, data)
}

// TLInfo describes the schema compiled into the library.
type TLInfo struct {
	Layer        int `json:"layer"`
	Functions    int `json:"functions"`
	Constructors int `json:"constructors"`
	Types        int `json:"types"`
}

// TLInfo needs no connection.
func (c *Client) TLInfo(ctx context.Context) (TLInfo, error) {
	var info TLInfo
	err := c.CallInto(ctx, "tl_info", nil, &info)
	return info, err
}

// TLDescribe returns the parameters and types of a TL function or constructor. It needs no connection.
func (c *Client) TLDescribe(ctx context.Context, name string) (json.RawMessage, error) {
	return c.Call(ctx, "tl_describe", map[string]string{"name": name})
}

const pollInterval = 500 * time.Millisecond

func (c *Client) nextUpdate(timeout time.Duration) ([]byte, bool, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, false, &Error{Code: ErrClosed.Code, Message: "client is closed"}
	}
	return nativeNextUpdate(c.ptr, timeout.Milliseconds())
}
