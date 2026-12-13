# ferogram Go binding

A Go module over the [ferogram-ffi](https://github.com/ankit-chaubey/ferogram/tree/main/ferogram-ffi) C ABI. It uses cgo, so you need a C compiler and the
native library.

- Handlers for commands, messages, edits, callback queries and raw updates, with filters
  (`Private()`, `Incoming()`, `Pattern(re)`, ...).
- `Start` logs in a bot or a user (phone code, resend, 2FA or QR) and asks on the terminal for
  whatever is missing.
- Friendly calls for sending, editing, deleting, forwarding, files, history, and peer lookup.
- Every call takes a `context.Context`. Calls use the library's async entry points, so a
  cancelled context returns right away and no OS thread sits blocked on the network.
- Every Telegram function of the current layer as `client.<Namespace>.<Method>(ctx, params)`, with
  one parameter struct per function. `api_gen.go` is generated from the ferogram-ffi schema.
- `Call`, `Invoke`, `TLEncode` and `TLDecode` for anything the typed layer misses.

## Quick start

```go
bot, _ := ferogram.New(ferogram.Config{APIID: 12345, APIHash: "...", SessionPath: "bot.session"})
defer bot.Close()

bot.OnCommand("start", func(ctx context.Context, m *ferogram.Message) {
	m.Reply(ctx, "hello", &ferogram.SendOptions{
		Buttons: [][]ferogram.Button{{{Text: "Yes", Data: "y"}}},
	})
})
bot.OnCallbackData("y", func(ctx context.Context, q *ferogram.CallbackQuery) {
	q.Answer(ctx, "ok", false)
})

bot.Start(ctx, ferogram.StartOptions{BotToken: "123:ABC"})
bot.Run(ctx)
```

A user account works the same with `StartOptions{}`. It asks for the phone, the code (`r` resends
it) and the 2FA password, or you can pass your own `Prompter` functions. Set `QR` to log in with a
QR code.

## Install

```sh
go get github.com/ferogram-dev/bindings/go
```

The module needs the native library to link and run. Download the prebuilt one for your platform
from a release (Linux and macOS, amd64 and arm64):

```sh
eval "$(go run github.com/ferogram-dev/bindings/go/cmd/ferogram-fetch -version 0.6.8 -env)"
```

This unpacks `lib/` and `include/` into `./ferogram-native` and exports `CGO_LDFLAGS` and the
loader path. Release tags for this module look like `go/vX.Y.Z`.

## Build the library yourself

Build it, then point cgo and the loader at it:

```sh
cargo build -p ferogram-ffi --profile dist   # in the ferogram repository
export CGO_LDFLAGS="-L$PWD/target/dist"
export LD_LIBRARY_PATH="$PWD/target/dist"      # DYLD_LIBRARY_PATH on macOS

cd go
go run ./examples/offline        # no account needed
go test ./...                    # no account needed
```

The examples that talk to Telegram are `examples/echobot` and `examples/login`.

## Helpers

```go
f, err := bot.SendFile(ctx, "@someone", "photo.jpg", &ferogram.FileOptions{Caption: "hi", AsPhoto: true})
h, err := bot.GetHistory(ctx, "@someone", 10, nil)     // h.Messages, h.Count
fw, err := m.ForwardTo(ctx, "me", nil)
p, err := bot.ResolvePeer(ctx, "@someone")             // p.Kind, p.ID, p.Input for raw calls

var e *ferogram.Error
if errors.As(err, &e) {
	if secs, ok := e.FloodWait(); ok { time.Sleep(time.Duration(secs) * time.Second) }
}
```

Wherever a generated call takes a peer, you can pass `"@name"`, a numeric id, a phone number or a
`t.me` link. It is resolved for you.

## Using the generated API

```go
res, err := client.Messages.GetHistory(ctx, ferogram.MessagesGetHistoryParams{
	Peer:  "@someone", // a string, a number, a phone or a t.me link
	Limit: 10,
})
```

How parameters map:

| TL | Go field |
|---|---|
| `int`, `long`, `double`, `string`, `Bool` | `int32`, `int64`, `float64`, `string`, `bool` |
| `bytes`, `int128`, `int256` | `[]byte` (sent as base64) |
| `Vector<scalar>` | slice of that scalar |
| any TL object or enum | `any`: a map with `"_"` for the constructor, or a plain string for a constructor with no fields |
| optional (flagged) scalar | pointer, build it with `ferogram.Ptr(v)` |
| optional `true` flag | `bool`, omitted when false |
| optional object or slice | `any` or slice, omitted when nil |

Go cannot tell a required scalar from zero, so a forgotten `Limit` is sent as 0. A required object
left as `nil` is rejected by the library with a message naming the field. `random_id` and the
flags fields are filled in for you.

Replies are `ferogram.Object` (a `map[string]any`), `[]any` for vectors and `bool` for
functions that answer Bool. Telegram `long` values above 2^53 come back as decimal strings.

## Regenerating

```sh
python3 generate.py            # reads ../schema/schema.json, runs gofmt
```

`../schema/schema.json` is the schema published with each ferogram-ffi release, and generating
doesn't need the native library. `TestGeneratedFileMatchesLibrary` fails when `api_gen.go` is older
than the library you run against, and CI runs `../scripts/check_generated.sh` to check every
language at once.

## The C header

`include/ferogram.h` is a copy of the repository's `include/ferogram.h`, because `go get` only
downloads this directory. Run `scripts/sync_header.sh` after the original changes. A test fails if
the two differ.

## Threads

The native library runs callbacks on its own worker threads. `goCallback` just copies the reply
and wakes the waiting goroutine. `Run` calls handlers one at a time in arrival order. Set
`Client.Concurrent` to run each one in its own goroutine.
