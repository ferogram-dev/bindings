import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  AuthError,
  Button,
  CallbackQuery,
  Client,
  ClosedError,
  FerogramError,
  LAYER,
  Message,
  NotConnectedError,
  RpcError,
  Update,
  findLibrary,
  stringify,
  toWire,
} from '../index';

type Recorded = { method: string; args: any };

/** A client whose calls go to a handler instead of Telegram. */
class Fake extends Client {
  calls: Recorded[] = [];
  constructor(private readonly handler: (method: string, args: any) => unknown = () => ({})) {
    super({ apiId: 1, apiHash: 'hash' });
  }
  async connect(): Promise<void> {}
  async call(method: string, args: object = {}): Promise<any> {
    const sent = JSON.parse(stringify(args));
    this.calls.push({ method, args: sent });
    const reply = this.handler(method, sent);
    if (reply instanceof Error) throw reply;
    return reply;
  }
}

const incoming = (over: Record<string, unknown> = {}) =>
  JSON.stringify({
    type: 'new_message', id: 5, chat_id: 77, chat_type: 'private', sender_id: 77,
    text: '/start now', date: 1, outgoing: false, ...over,
  });

const answers = (...values: string[]) => {
  let i = 0;
  return () => values[i++];
};

const authError = () => new AuthError(-9, 'wrong');

test('the native library answers offline', async () => {
  const c = new Client({ apiId: 1, apiHash: 'hash' });
  try {
    const info = await c.call('tl_info');
    assert.ok(info.functions > 800);
    assert.equal(info.layer, LAYER);
    await assert.rejects(c.call('get_me'), (e) => e instanceof NotConnectedError && e.code === -6);
    assert.equal(c.encode('users.getUsers', { id: ['inputUserSelf'] }).length, 16);
    assert.equal(c.decode('account.checkUsername', Buffer.from('b5757299', 'hex')), true);
    assert.match(c.nativeVersion, /^\d+\.\d+\.\d+/);
  } finally {
    c.close();
  }
});

test('a bad config throws', () => {
  assert.throws(() => new Client({ apiId: 0, apiHash: 'hash' }), FerogramError);
});

test('a failed connect rejects, through a callback from the Rust runtime', async () => {
  const c = new Client({ apiId: 1, apiHash: 'x', config: { dc_addr: '127.0.0.1:1' } });
  try {
    await assert.rejects(c.connect(), (e) => e instanceof FerogramError && e.code === -12);
  } finally {
    c.close();
  }
});

test('many calls at once all resolve', async () => {
  const c = new Client({ apiId: 1, apiHash: 'hash' });
  try {
    const all = await Promise.all(Array.from({ length: 60 }, () => c.call('tl_info')));
    assert.ok(all.every((r) => r.layer === LAYER));
  } finally {
    c.close();
  }
});

test('calls after close fail with ClosedError', async () => {
  const c = new Client({ apiId: 1, apiHash: 'hash' });
  c.close();
  c.close();
  await assert.rejects(c.call('tl_info'), ClosedError);
});

test('bigint and bytes serialize as the library expects', () => {
  assert.equal(stringify({ id: 9007199254740993n }), '{"id":"9007199254740993"}');
  assert.equal(stringify({ data: Buffer.from([1, 2, 3]) }), '{"data":"AQID"}');
  assert.equal(stringify({ data: new Uint8Array([1, 2, 3]), skipped: undefined }), '{"data":"AQID"}');
});

test('options are converted to wire names', () => {
  const wire = toWire({ replyTo: 3, noWebpage: true, buttons: [[Button.webApp('w', 'https://w'), Button.copyText('c', 't')]] });
  assert.deepEqual(wire, {
    reply_to: 3,
    no_webpage: true,
    buttons: [[{ text: 'w', web_app: 'https://w' }, { text: 'c', copy_text: 't' }]],
  });
});

test('generated API fills defaults and passes parameters', async () => {
  const f = new Fake();
  try {
    await f.messages.getHistory({ peer: '@telegram', limit: 3 });
    const { method, args } = f.calls[0];
    assert.equal(method, 'messages.getHistory');
    assert.equal(args.peer, '@telegram');
    assert.equal(args.limit, 3);
    assert.equal(args.offset_id, 0);
    assert.equal(args.hash, 0);
    await f.messages.sendMessage({ peer: '@x', message: 'hi', silent: true });
    assert.deepEqual(f.calls[1].args, { peer: '@x', message: 'hi', silent: true });
    await f.help.getConfig();
    assert.equal(f.calls[2].method, 'help.getConfig');
  } finally {
    f.close();
  }
});

test('send_message packs options and buttons', async () => {
  const f = new Fake(() => ({ type: 'message', id: 9, chat_id: 77, text: 'x' }));
  try {
    const m = await f.sendMessage('me', 'hi', {
      silent: true,
      replyTo: 4,
      buttons: [[Button.callback('Yes', 'y'), Button.url('Docs', 'https://x')]],
    });
    assert.ok(m instanceof Message);
    assert.equal(m.id, 9);
    assert.deepEqual(f.calls[0].args, {
      peer: 'me', text: 'hi', silent: true, reply_to: 4,
      buttons: [[{ text: 'Yes', data: 'y' }, { text: 'Docs', url: 'https://x' }]],
    });
  } finally {
    f.close();
  }
});

test('reply quotes and respond does not', async () => {
  const f = new Fake(() => ({ type: 'message', id: 9, chat_id: 77 }));
  try {
    const m = f.updateFromJson(incoming()) as Message;
    await m.reply('a');
    await m.respond('b');
    assert.equal(f.calls[0].args.reply_to, 5);
    assert.equal(f.calls[0].args.peer, 77);
    assert.equal('reply_to' in f.calls[1].args, false);
  } finally {
    f.close();
  }
});

test('edit, delete, forward, history and files', async () => {
  const msg = { type: 'message', id: 1, chat_id: 77, text: 't' };
  const f = new Fake((method) => (method === 'send_file' ? msg : { messages: [msg, msg] }));
  try {
    const m = f.updateFromJson(incoming()) as Message;
    await m.edit('new');
    await m.delete();
    const fwd = await m.forwardTo('@other', { dropAuthor: true });
    assert.deepEqual(f.calls[0].args, { peer: 77, message_id: 5, text: 'new' });
    assert.deepEqual(f.calls[1].args, { ids: [5], peer: 77, revoke: true });
    assert.deepEqual(f.calls[2].args, { to: '@other', from: 77, ids: [5], drop_author: true });
    assert.equal(fwd.length, 2);
    assert.ok(fwd[0] instanceof Message);

    const hist = await f.getHistory('@x', 5, { offsetId: 9 });
    assert.equal(hist.length, 2);
    assert.deepEqual(f.calls[3].args, { peer: '@x', limit: 5, offset_id: 9 });

    const file = await f.sendFile('@x', '/tmp/a.png', { caption: 'hi', asPhoto: true, silent: true });
    assert.equal(file.id, 1);
    assert.deepEqual(f.calls[4].args, { peer: '@x', path: '/tmp/a.png', caption: 'hi', as_photo: true, silent: true });
    await f.getMessages('@x', [1, 2]);
    await f.resolvePeer('@x');
    assert.deepEqual(f.calls[5].args, { peer: '@x', ids: [1, 2] });
    assert.equal(f.calls[6].method, 'resolve_peer');
  } finally {
    f.close();
  }
});

test('callback queries', async () => {
  const f = new Fake((method) => (method === 'answer_callback' ? { answered: true } : {}));
  try {
    const q = f.updateFromJson(
      JSON.stringify({ type: 'callback_query', query_id: 3, chat_id: 77, message_id: 8, data: { base64: 'eQ==', text: 'y' } }),
    ) as CallbackQuery;
    assert.ok(q instanceof CallbackQuery);
    assert.equal(q.data, 'y');
    assert.equal(await q.answer('ok'), true);
    await q.edit('done');
    assert.deepEqual(f.calls[0].args, { query_id: 3, text: 'ok', alert: false });
    assert.equal(f.calls[1].args.message_id, 8);
  } finally {
    f.close();
  }
});

test('message filters', async () => {
  const f = new Fake();
  try {
    const hits: string[] = [];
    f.onMessage({ command: 'start' }, (m) => void hits.push(`cmd:${m.id}`));
    f.onMessage({ pattern: /^hel+o/, private: true }, (m) => void hits.push(`pat:${m.id}`));
    f.onMessage({ edited: true, outgoing: true }, (m) => void hits.push(`all:${m.type}:${m.id}`));
    const send = (over: Record<string, unknown>) => f.dispatch(f.updateFromJson(incoming(over)));
    await send({});
    await send({ id: 6, text: '/startx' });
    await send({ id: 7, text: '/start@bot' });
    await send({ id: 8, text: 'hello', chat_type: 'group' });
    await send({ id: 9, text: 'hello' });
    await send({ id: 10, text: 'hello', outgoing: true });
    await send({ id: 11, type: 'message_edited', text: 'edit' });
    assert.deepEqual(hits, [
      'cmd:5', 'all:new_message:5', 'all:new_message:6', 'cmd:7', 'all:new_message:7',
      'all:new_message:8', 'pat:9', 'all:new_message:9', 'all:new_message:10', 'all:message_edited:11',
    ]);
  } finally {
    f.close();
  }
});

test('callback and generic handlers', async () => {
  const f = new Fake();
  try {
    const seen: string[] = [];
    f.onCallbackQuery({ data: 'y' }, (q) => void seen.push(`yes:${q.data}`));
    f.onCallbackQuery((q) => void seen.push(`any:${q.data}`));
    f.onUpdate('raw', (u) => void seen.push(`raw:${u.raw.name}`));
    const cb = (d: string) => f.updateFromJson(JSON.stringify({ type: 'callback_query', data: { text: d } }));
    await f.dispatch(cb('y'));
    await f.dispatch(cb('n'));
    await f.dispatch(f.updateFromJson(JSON.stringify({ type: 'raw', name: 'updateX' })));
    assert.deepEqual(seen, ['yes:y', 'any:y', 'any:n', 'raw:updateX']);
    assert.ok(f.updateFromJson('{"type":"raw"}') instanceof Update);
  } finally {
    f.close();
  }
});

test('a throwing handler is reported and does not stop the others', async () => {
  const f = new Fake();
  try {
    const errors: unknown[] = [];
    f.onError = (e) => errors.push(e);
    const ran: number[] = [];
    f.onMessage(() => {
      throw new Error('boom');
    });
    f.onMessage(async () => {
      throw new Error('async boom');
    });
    f.onMessage((m) => void ran.push(m.id));
    await f.dispatch(f.updateFromJson(incoming()));
    assert.equal(errors.length, 2);
    assert.deepEqual(ran, [5]);
  } finally {
    f.close();
  }
});

test('start logs a bot in, and skips login when authorized', async () => {
  const bot = new Fake((m) => {
    if (m === 'is_authorized') return { authorized: false };
    if (m === 'get_me') return { id: 5, bot: true };
    return { status: 'ok' };
  });
  const authorized = new Fake((m) => (m === 'is_authorized' ? { authorized: true } : { id: 1 }));
  try {
    const me = await bot.start({ botToken: '1:x' });
    assert.equal(me.bot, true);
    assert.deepEqual(bot.calls.map((c) => c.method), ['is_authorized', 'bot_sign_in', 'get_me']);
    await authorized.start({ botToken: 'ignored' });
    assert.deepEqual(authorized.calls.map((c) => c.method), ['is_authorized', 'get_me']);
  } finally {
    bot.close();
    authorized.close();
  }
});

test('start logs a user in with resend, a wrong code and a password', async () => {
  let signIns = 0;
  const f = new Fake((m, a) => {
    switch (m) {
      case 'is_authorized': return { authorized: false };
      case 'request_login_code':
      case 'resend_code': return { status: 'code_required', phone: '+1', phone_code_hash: 'h' };
      case 'sign_in': return ++signIns === 1 ? authError() : { status: 'password_required', hint: 'pet' };
      case 'check_password': return a.password === 'good' ? { status: 'ok' } : authError();
      case 'get_me': return { id: 9 };
    }
    return new Error(`unexpected ${m}`);
  });
  const stderr = console.error;
  console.error = () => {};
  try {
    const me = await f.start({ phone: '+1555', code: answers('r', '111', '222'), password: answers('bad', 'good') });
    assert.equal(me.id, 9);
    assert.deepEqual(f.calls.map((c) => c.method), [
      'is_authorized', 'request_login_code', 'resend_code', 'sign_in', 'sign_in',
      'check_password', 'check_password', 'get_me',
    ]);
  } finally {
    console.error = stderr;
    f.close();
  }
});

test('start gives up after the allowed attempts', async () => {
  const f = new Fake((m) => (m === 'is_authorized' ? { authorized: false } : m === 'request_login_code' ? { status: 'code_required' } : authError()));
  const stderr = console.error;
  console.error = () => {};
  try {
    await assert.rejects(f.start({ phone: '+1', code: answers('1', '2', '3', '4'), attempts: 3 }), AuthError);
    assert.equal(f.calls.filter((c) => c.method === 'sign_in').length, 3);
  } finally {
    console.error = stderr;
    f.close();
  }
});

test('start logs in with a QR code', async () => {
  let checks = 0;
  const f = new Fake((m) => {
    if (m === 'is_authorized') return { authorized: false };
    if (m === 'qr_login') return { url: 'tg://login?token=t', expires: 1 };
    if (m === 'qr_check') return ++checks < 3 ? { status: 'pending' } : { status: 'ok' };
    return { id: 2 };
  });
  f.qrPollMs = 1;
  try {
    const shown: string[] = [];
    await f.start({ qr: (url) => void shown.push(url) });
    assert.deepEqual(shown, ['tg://login?token=t']);
    assert.equal(checks, 3);
  } finally {
    f.close();
  }
});

test('login helpers send the right arguments', async () => {
  const f = new Fake(() => ({ status: 'code_required' }));
  try {
    await f.resendCode('sms');
    await f.signInWith('+1', 'h', '123');
    await f.requestLoginCode('+1');
    await f.checkPassword('pw');
    assert.deepEqual(f.calls.map((c) => c.args), [
      { reason: 'sms' },
      { phone: '+1', phone_code_hash: 'h', code: '123' },
      { phone: '+1' },
      { password: 'pw' },
    ]);
  } finally {
    f.close();
  }
});

test('events() streams updates and ends when the client closes', async () => {
  const f = new Fake();
  (f as any).ensurePump = () => {};
  const got: number[] = [];
  const reader = (async () => {
    for await (const u of f.events()) got.push((u as Message).id);
  })();
  await new Promise((r) => setTimeout(r, 5));
  const push = (id: number) => {
    for (const sink of (f as any).iterators) sink(f.updateFromJson(incoming({ id })));
  };
  push(1);
  push(2);
  await new Promise((r) => setTimeout(r, 5));
  f.close();
  await reader;
  assert.deepEqual(got, [1, 2]);
});

test('run() resolves when the client is closed', async () => {
  const f = new Fake();
  (f as any).ensurePump = () => {};
  (f as any).start = async () => ({});
  const done = f.run();
  setTimeout(() => f.close(), 10);
  await done;
});

test('floodWait is parsed from RPC errors', () => {
  assert.equal(new RpcError(-3, 'RPC 420: FLOOD_WAIT (value: 30)', 420).floodWait, 30);
  assert.equal(new RpcError(-3, 'RPC 400: PEER_ID_INVALID', 400).floodWait, undefined);
});

test('findLibrary honours an explicit path and reports a missing one', () => {
  assert.equal(findLibrary('/x/libferogram_ffi.so'), '/x/libferogram_ffi.so');
  const saved = process.env.FEROGRAM_LIB;
  delete process.env.FEROGRAM_LIB;
  try {
    assert.throws(() => findLibrary(), /FEROGRAM_LIB/);
  } finally {
    if (saved !== undefined) process.env.FEROGRAM_LIB = saved;
  }
});

test('a script that only awaits a call prints the reply and exits by itself', () => {
  const { execFileSync } = require('node:child_process') as typeof import('node:child_process');
  const out = execFileSync(
    process.execPath,
    ['-e', "const {Client}=require(process.argv[1]);(async()=>{const c=new Client({apiId:1,apiHash:'h'});console.log((await c.call('tl_info')).layer);c.close();})()", require.resolve('../index')],
    { encoding: 'utf8', timeout: 20000, env: process.env },
  );
  assert.equal(out.trim(), String(LAYER));
});

test('a connected-then-failed client does not keep the process alive', () => {
  const { execFileSync } = require('node:child_process') as typeof import('node:child_process');
  const out = execFileSync(
    process.execPath,
    ['-e', "const {Client}=require(process.argv[1]);(async()=>{const c=new Client({apiId:1,apiHash:'h',config:{dc_addr:'127.0.0.1:1'}});try{await c.connect()}catch(e){console.log('code',e.code)}})()", require.resolve('../index')],
    { encoding: 'utf8', timeout: 20000, env: process.env },
  );
  assert.equal(out.trim(), 'code -12');
});
