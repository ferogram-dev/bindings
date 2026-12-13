# ferogram-ffi for Python

A Telegram client for Python, built on the ferogram Rust library. The wheel bundles the native
library, so there is nothing else to install.

```python
from ferogram_ffi import Client

bot = Client(api_id=12345, api_hash="...", bot_token="123:ABC", session="bot.session")

@bot.on_message(command="start")
def start(msg):
    msg.reply("hello")

@bot.on_message
def echo(msg):
    msg.reply(msg.text)

bot.run()
```

## User accounts

```python
with Client(12345, "...", session="me.session") as app:
    app.start()                       # asks for phone, code and 2FA password
    app.send_message("me", "hi")
    for m in app.get_history("@telegram", limit=5):
        print(m.text)
```

`start()` also accepts `phone`, `code` and `password`, as values or callables.

## Buttons

```python
msg.reply("Pick one", buttons=[[{"text": "Yes", "data": "y"}, {"text": "Docs", "url": "https://..."}]])

@bot.on_callback_query(data="y")
def yes(q):
    q.answer("ok")
    q.edit("You picked yes")
```

## Every Telegram method

Every function of the current Telegram layer is available by name, and peers are resolved for you:

```python
app.messages.get_history("@telegram", limit=3)
app.users.get_users(["@durov"])
app.channels.get_full_channel("@telegram")
app.call("messages.getHistory", peer="@telegram", limit=3)     # same thing, by TL name
```

These methods are generated from the ferogram-ffi schema with `python3 generate.py`. For a new
Telegram layer, regenerate `_api.py`. Results are plain dicts, and objects keep their TL
constructor under `"_"`.

## asyncio

```python
from ferogram_ffi.aio import AsyncClient

async with AsyncClient(12345, "...", session="me.session") as app:
    await app.start()
    await app.send_message("me", "hi")
    async for update in app.updates():
        print(update.raw["type"])
```

## Errors

`FerogramError` has `.code` and `.rpc_code`. Subclasses are `RpcError` (`.flood_wait` is the
number of seconds to wait), `AuthError`, `NotConnectedError` and `ClosedError`.

## Building a wheel

```
FEROGRAM_LIB_PATH=/path/to/libferogram_ffi.so python3 build_wheel.py [plat-tag]
```
