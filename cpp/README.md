# ferogram for C++

A header-only C++17 wrapper around the ferogram C ABI. The only dependency is the native library,
since it brings its own small JSON type. A bot takes a few lines, and the typed API for every
Telegram function uses C++20 designated initializers.

```cpp
#include "ferogram/ferogram.hpp"
using namespace ferogram;

int main() {
  ClientOptions o;
  o.api_id = 12345;
  o.api_hash = "...";
  o.bot_token = "123:ABC";
  o.session = "bot.session";
  Client bot(o);

  bot.on_message({.command = "start"}, [](Message& m) {
    SendOptions opts;
    opts.buttons = {{Button::callback("Yes", "y")}};
    m.reply("hello", opts);
  });
  bot.on_callback_query("y", [](CallbackQuery& q) { q.answer("ok"); q.edit("You picked yes"); });

  bot.run();
}
```

`{.command = "start"}` needs C++20. In C++17, build the filter first: `MessageFilter f; f.command = "start";`.

## User accounts

```cpp
Client app(o);
app.start();                          // asks for phone, code and 2FA password
app.send_message("me", "hi");
for (const Message& m : app.get_history("@telegram", 5)) std::cout << m.text() << "\n";
```

`start()` takes `StartOptions` with `phone`, `code` and `password` callbacks, plus `attempts` and
`qr` (called with the login URL, so you can show it as a QR code). Answer `r` to the code prompt
to get it resent.

## Every Telegram method

Include `ferogram/api.hpp` (C++20). Each function has a parameter struct. Required fields come
first, optional ones are `std::optional`, and fields that default to zero (`offset_id`, `hash` and
so on) can be left out:

```cpp
#include "ferogram/api.hpp"

api::Api api(app);
Json history = api.messages.get_history({.peer = "@telegram", .limit = 3});
api.users.get_users({.id = {Peer("@durov")}});
app.call("messages.getHistory", Json::object({{"peer", "@telegram"}, {"limit", 3}}));   // by TL name
```

Peers can be `"@name"`, `"me"`, a number, a phone number or a `t.me` link, and they are resolved
for you. `api.hpp` is generated from the ferogram-ffi schema with `python3 generate.py`. For a new
Telegram layer, just regenerate it. Results are `Json` values, and TL objects keep their
constructor under `"_"`.

## Json

```cpp
Json r = app.call("get_me");
r["first_name"].str();               // "" when missing or not a string
r["id"].integer();                   // numeric strings count, large ids arrive as strings
r["a"]["b"][0].is_null();            // reading never inserts or throws
Json::object({{"k", Json::array({1, "x"})}}).set("more", true).dump();
```

## Async calls

```cpp
std::future<Json> f = app.call_async("get_me");   // completes on the library's own threads
Json me = f.get();
```

No thread waits for the reply. Handlers registered with `on_message` and friends run on the thread
that calls `run()`, one update at a time.

## Errors

`ferogram::Error` has `code()` and `rpc_code()`. Subclasses are `RpcError` (`flood_wait()` is the
number of seconds to wait), `AuthError`, `NotConnectedError` and `ClosedError`. Exceptions thrown
by handlers go to `bot.on_error`.

## Build

```
cmake -S . -B build -DFEROGRAM_LIB_DIR=/path/to/lib -DFEROGRAM_BUILD_TESTS=ON -DFEROGRAM_BUILD_EXAMPLES=ON
cmake --build build && ctest --test-dir build
```

In your own project, use `add_subdirectory(bindings/cpp)` and
`target_link_libraries(app PRIVATE ferogram::ferogram)`. Without CMake, add `include/` to the
include path and link `-lferogram_ffi -pthread`.

## Notes

- `Client` can be neither copied nor moved, because `Message` objects point back at it.
- `Client::call` is virtual, so tests can subclass it and record calls, like `tests/test_offline.cpp` does.
- GCC and Clang warn under `-Wextra` about omitted designated fields. The CMake target turns that warning off.
