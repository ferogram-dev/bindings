# ferogram for Java

The Java binding is the Kotlin library. It is plain JVM bytecode with Java-friendly signatures,
so one implementation serves both languages. It depends only on JNA, and the native library ships
inside the jar.

```java
import ferogram.*;
import java.util.Arrays;

Client bot = new Client(12345, "api_hash", "bot.session", null, "123:ABC");

bot.onMessage("start", msg -> msg.reply("Pick one:", null, null,
        Arrays.asList(Arrays.asList(Button.callback("Yes", "yes"), Button.callback("No", "no")))));

bot.onCallbackQuery(q -> {
    q.answer("You picked " + q.getData());
    q.edit("You picked: " + q.getData());
});

bot.run();
```

## User accounts

```java
try (Client app = new Client(12345, "api_hash", "me.session")) {
    app.start();                       // asks for phone, code and 2FA password
    app.sendMessage("me", "hi");
    for (Message m : app.getHistory("me", 3)) System.out.println(m.getText());
}
```

## Every Telegram method

Every Telegram function works by name or as typed methods. Java has no default arguments, so the typed
methods take every parameter and you pass `null` for optional ones:

```java
app.getApi().getMessages().getHistory("@telegram", 3, 0, 0, 0, 0, 0, 0L);
app.call("messages.getHistory", Map.of("peer", "@telegram", "limit", 3));   // same thing, by TL name
```

Results are `Map<String, Object>` and `List<Object>`. Read them with `JsonObjects.str(map, "key")`,
`obj`, `list`, `longOf`, `intOf` and `bool`, or just cast.

## Differences from Kotlin

- Handlers take `java.util.function.Consumer`: `onMessage(handler)`, `onMessage(command, handler)`,
  `onCallbackQuery(handler)`, `onCallbackQuery(data, handler)` and `onUpdate(type, handler)`.
- Optional arguments are covered by overloads, so `msg.reply("hi")`, `app.getHistory("me", 3)` and
  `new Client(id, hash, session)` all work. To set a later option, pass `null` for the earlier ones.
- `Button.callback`, `Button.url`, `Button.webApp` and `Button.copyText` build keyboard buttons.
- `Client` is `Closeable`, so use try-with-resources.

## Build

The Gradle project in this folder pulls in `../kotlin` as a composite build:

```
gradle build
```

To bundle the native library into the jar, see the Kotlin README. You can also set `FEROGRAM_LIB`
to its path.
