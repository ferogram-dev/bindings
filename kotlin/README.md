# ferogram for Kotlin / JVM

A Telegram client for Kotlin and Java, built on the ferogram Rust library. The only dependency is
JNA, and the native library ships inside the jar.

```kotlin
import ferogram.*

val bot = Client(12345, "api_hash", botToken = "123:ABC", session = "bot.session")

bot.onMessage(command = "start") { msg ->
    msg.reply("hello", buttons = listOf(listOf(Button("Yes", data = "y"))))
}

bot.onCallbackQuery(data = "y") { q ->
    q.answer("ok")
    q.edit("You picked yes")
}

bot.run()
```

## User accounts

```kotlin
Client(12345, "api_hash", session = "me.session").use { app ->
    app.start()                        // asks for phone, code and 2FA password
    app.sendMessage("me", "hi")
    app.getHistory("@telegram", limit = 5).forEach { println(it.text) }
}
```

`start()` also takes `phone`, `code` and `password` as lambdas.

## Every Telegram method

Every function of the current Telegram layer is a typed extension property, and peers are resolved for
you:

```kotlin
app.messages.getHistory("@telegram", limit = 3)
app.users.getUsers(listOf("@durov"))
app.call("messages.getHistory", "peer" to "@telegram", "limit" to 3)   // same thing, by TL name
```

`Api.kt` is generated from the ferogram-ffi schema with `python3 generate.py`. For a new Telegram
layer, just regenerate it. Results are plain maps and lists, and TL objects keep their constructor
under `"_"`. The helpers `obj`, `list`, `str`, `long`, `int` and `bool` read them.

## Errors

`FerogramException` has `code` and `rpcCode`. Subclasses are `RpcException` (`floodWait` is the
number of seconds to wait), `AuthException`, `NotConnectedException` and `ClosedException`.

## Native library

JNA looks for the library in this order: the path passed as `libPath`, the `FEROGRAM_LIB`
environment variable, then the copy bundled in the jar under `<platform>/` (for example
`linux-x86-64/libferogram_ffi.so`).

To build a jar with every platform inside, download the release archives into one folder and run:

```
scripts/bundle_natives.sh /path/to/archives
gradle build
```

On Android, add `net.java.dev.jna:jna:5.14.0@aar` and put the per-ABI library under
`src/main/jniLibs/<abi>/`. Nothing else is needed, it loads by name.

## Notes

- The `len` and `cap` fields of the native buffer are `Long`, so only 64-bit platforms work.
- Handlers run on the thread that calls `run()`. `runInBackground()` starts that loop on its own
  thread.
- Tests need the library: `FEROGRAM_LIB=/path/to/libferogram_ffi.so gradle check`.
