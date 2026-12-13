# ferogram for Node.js and TypeScript

A Telegram client for Node.js, written in TypeScript on top of the ferogram Rust library. It calls
the native library through [koffi](https://koffi.dev), so there is no compiler or node-gyp step.
Everything returns promises, and updates are pushed to you instead of polled.

```ts
import { Button, Client } from 'ferogram-ffi';

const bot = new Client({ apiId: 12345, apiHash: '...', botToken: '123:ABC', session: 'bot.session' });

bot.onMessage({ command: 'start' }, (msg) =>
  msg.reply('hello', { buttons: [[Button.callback('Yes', 'y')]] }),
);

bot.onCallbackQuery({ data: 'y' }, async (q) => {
  await q.answer('ok');
  await q.edit('You picked yes');
});

bot.run();
```

Plain JavaScript works too: `const { Client } = require('ferogram-ffi')`.

## User accounts

```ts
const app = new Client({ apiId: 12345, apiHash: '...', session: 'me.session' });
await app.start();                      // asks for phone, code and 2FA password
await app.sendMessage('me', 'hi');
for (const m of await app.getHistory('@telegram', 5)) console.log(m.text);
app.close();
```

`start()` also takes `phone`, `code` and `password` as values or functions, plus `attempts` and
`qr` (called with the login URL, so you can show it as a QR code). Answer `r` to the code prompt
to get it resent.

## Every Telegram method

Every function of the current Telegram layer is a typed method, grouped by namespace. Each takes one
object whose fields are the TL parameters, and peers are resolved for you:

```ts
await app.messages.getHistory({ peer: '@telegram', limit: 3 });
await app.users.getUsers({ id: ['@durov'] });
await app.call('messages.getHistory', { peer: '@telegram', limit: 3 });   // same thing, by TL name
```

`src/api.ts` is generated from the ferogram-ffi schema with `python3 generate.py`. For a new
Telegram layer, just regenerate it. Results are plain objects, and TL objects keep their
constructor under `_`. Use `bigint` for large numbers and `Uint8Array` for bytes.

## Updates

Handlers run one update at a time, in order. Pass `concurrent: true` to run them in parallel.

```ts
bot.onMessage({ pattern: /hello/i, private: true }, (m) => m.reply('hi'));
bot.onMessage({ edited: true }, (m) => console.log('edited', m.text));
bot.onUpdate('message_deleted', (u) => console.log(u.raw));
bot.onError = (err) => report(err);

for await (const update of bot.events()) console.log(update.type);   // or read them as a stream
```

`run()` logs in and keeps the process alive until `close()`. The process also stays alive while a
call is still pending.

## Errors

`FerogramError` has `code` and `rpcCode`. Subclasses are `RpcError` (`floodWait` is the number of
seconds to wait), `AuthError`, `NotConnectedError` and `ClosedError`.

## Native library

The library is looked up in this order: the `lib` option, the `FEROGRAM_LIB` environment
variable, then `native/<platform>-<arch>/` inside the package (for example
`native/linux-x64/libferogram_ffi.so`).

To build a package with every platform inside, download the release archives into one folder:

```
scripts/bundle_natives.sh /path/to/archives
npm run build && npm pack
```

## Development

```
FEROGRAM_LIB=/path/to/libferogram_ffi.so npm test
npm run check:examples
```
