# ferogram bindings

Bindings for [ferogram](https://github.com/ankit-chaubey/ferogram), the Rust Telegram MTProto
library, in Python, Kotlin, Java, Go, Node.js and C++.

Every binding sits on the C ABI from
[`ferogram-ffi`](https://github.com/ankit-chaubey/ferogram/tree/main/ferogram-ffi). Networking,
encryption, sessions and login all happen in the Rust library. The binding only adds a nice API
for its language, plus a typed method for every Telegram function.

| Language | Directory | Loads the library through |
|---|---|---|
| Python | [`python/`](python) | ctypes |
| Kotlin | [`kotlin/`](kotlin) | JNA |
| Java | [`java/`](java) | the Kotlin library, with Java-friendly signatures |
| Go | [`go/`](go) | cgo |
| Node.js / TypeScript | [`node/`](node) | koffi |
| C++ | [`cpp/`](cpp) | linking (header only) |

```python
from ferogram_ffi import Client

bot = Client(12345, "api_hash", bot_token="123:ABC", session="bot.session")

@bot.on_message(command="start")
def start(msg):
    msg.reply("hello")

bot.run()
```

All bindings work the same way:

- Handlers with filters.
- A `start()` that logs in a bot or a user (phone code, resend, 2FA, QR).
- Helpers for messages, files, history and peers.
- Errors that expose `flood_wait`.
- Every Telegram function of the current layer as a typed method, like
  `client.messages.get_history(...)`.

Peers can be a `"@name"`, a number, a phone number or a link. Each directory has its own README
with examples.

## How it fits together

```
ferogram repository          this repository
-------------------          ---------------
ferogram-ffi (Rust)  commit  build-native builds libferogram_ffi for every platform
  ferogram.h        ------>  release native-vX.Y.Z: libraries, ferogram.h, schema.json
  schema.json                NATIVE_VERSION, include/ferogram.h, schema/schema.json
                             --generate--> typed API in python/ kotlin/ java/ go/ node/ cpp/
```

- **The native library is always needed to run.** It is the Rust client. Each package bundles it,
  or you point `FEROGRAM_LIB` at a copy.
- **The generated typed API is optional.** It builds a JSON object and calls the library, so
  `client.call("messages.getHistory", {...})` does the same thing in every language. A generated
  file that is one Telegram layer behind never breaks anything.
- **Generating needs no compiled library**, only `schema/schema.json`.

The bindings depend on the native build through three files: the shared library, `ferogram.h` and the
schema. That is all you need to write a binding for another language. See
[`docs/abi.md`](docs/abi.md) and the
[ABI guide](https://github.com/ankit-chaubey/ferogram/tree/main/ferogram-ffi#writing-your-own-binding).

## Layout

| Path | Contents |
|---|---|
| `NATIVE_VERSION` | The native release (`native-vX.Y.Z`) everything here is built and tested against |
| `include/ferogram.h` | The C header of that release. Go and C++ keep their own copy |
| `docs/abi.md` | The ABI reference of that release: rules, JSON methods and update types |
| `schema/schema.json` | Every Telegram function, constructor and type of that release |
| `tools/` | `schema_common.py` (shared by the generators) and `dump_schema.py` |
| `scripts/` | Fetching, syncing, checking and packaging |
| `python/` `kotlin/` `java/` `go/` `node/` `cpp/` | The bindings, each with its own README, tests and generator |

## Working on it

```bash
scripts/fetch_native.sh                 # download the native release named in NATIVE_VERSION into native/
lib=$(scripts/host_lib.sh)              # unpack the library for this machine and print its path
python3 scripts/check_native.py "$lib"  # check version, ABI and Telegram layer
export FEROGRAM_LIB="$lib"
```

Then run a binding's tests from its directory:

| | |
|---|---|
| Python | `cd python && python -m unittest discover -s tests` |
| Go | `cd go && CGO_LDFLAGS=-L$(dirname $FEROGRAM_LIB) LD_LIBRARY_PATH=$(dirname $FEROGRAM_LIB) go test ./...` |
| Node | `cd node && npm install && npm test` |
| Kotlin / Java | `cd kotlin && gradle build`, then `cd ../java && gradle check` |
| C++ | `cmake -S cpp -B build -DFEROGRAM_LIB_DIR=$(dirname $FEROGRAM_LIB) -DFEROGRAM_BUILD_TESTS=ON && cmake --build build && ctest --test-dir build` |

Regenerate and check:

```bash
scripts/regenerate.sh       # rewrite every typed API from schema/schema.json (needs Go for gofmt)
scripts/check_generated.sh  # fail if a generated file or header copy is out of date
```

## Following ferogram

Releases here are built by two workflows, both run by hand.

1. **`build-native`** takes a ferogram commit hash, builds the library for every platform from that
   commit and publishes it as the release `native-vX.Y.Z` of this repository, together with
   `ferogram.h`, the schema and `SHA256SUMS.txt`. Then it opens a pull request that sets
   `NATIVE_VERSION`, copies the header and schema, and regenerates the typed APIs.
2. CI runs every binding's tests against the new library. The diff of `schema/schema.json` shows
   what changed in the Telegram layer. Merge the pull request.
3. **`release`** runs when you tag `vX.Y.Z`. It builds the packages from the pinned native release.

Nothing is needed in the ferogram repository. It only has to be pushed.

To do it by hand, set `NATIVE_VERSION`, then run `scripts/fetch_native.sh && scripts/sync.sh`.
To try an unreleased build, put it in a folder with a `SHA256SUMS.txt` and run
`FEROGRAM_RELEASE_DIR=<folder> scripts/fetch_native.sh`, or use `tools/dump_schema.py <library>`.

A release attaches a wheel per platform, an npm package and a jar, each with the native libraries
bundled. Nothing is pushed to PyPI, npm or Maven Central yet. Go only needs a tag of the form
`go/vX.Y.Z`, and the C++ wrapper is used straight from this repository.

## Versioning

- `NATIVE_VERSION` pins the exact native release. Each binding checks `fg_abi_version()`
  when it loads the library and refuses a different one.
- Bindings follow ferogram's version. `0.6.8` here means built for ferogram-ffi `0.6.8`.
- The library only ever adds JSON methods and fields. An older binding keeps working with a newer
  library, it just lacks the new typed methods.

## License

MIT or Apache-2.0, at your option.
