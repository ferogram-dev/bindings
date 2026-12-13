import * as readline from 'node:readline/promises';
import type { Caller, PeerLike, TlObject } from './caller';
import { AuthError, ClosedError, FerogramError } from './errors';
import {
  CallbackQuery,
  FileOptions,
  ForwardOptions,
  Message,
  SendOptions,
  Update,
  toWire,
  wrapUpdate,
} from './events';
import { NativeLib } from './native';
import { ApiNamespaces, buildApi } from './api';

export interface ClientOptions {
  apiId: number;
  apiHash: string;
  /** Session file path. */
  session?: string;
  /** A session exported by exportSessionString(). */
  sessionString?: string;
  botToken?: string;
  /** Path of the native library; defaults to FEROGRAM_LIB or the bundled copy. */
  lib?: string;
  /** Extra library settings such as socks5, dc_addr, catch_up or pfs. */
  config?: Record<string, unknown>;
  /** Run handlers at the same time instead of one update after another. */
  concurrent?: boolean;
}

export interface MessageFilter {
  /** Matches /name and /name@bot. */
  command?: string;
  pattern?: RegExp;
  /** true for private chats only, false to exclude them. */
  private?: boolean;
  /** Include the account's own messages. */
  outgoing?: boolean;
  /** Also deliver edited messages. */
  edited?: boolean;
}

export interface StartOptions {
  botToken?: string;
  phone?: string | (() => string | Promise<string>);
  /** A code of "r" asks Telegram to send it again. */
  code?: () => string | Promise<string>;
  password?: () => string | Promise<string>;
  /** Log in with a QR code: called with the login URL, again when it renews. */
  qr?: (url: string) => void | Promise<void>;
  /** Wrong codes or passwords allowed before giving up. Default 5. */
  attempts?: number;
}

type Handler = {
  types: Set<string>;
  match: (u: any) => boolean;
  fn: (u: any) => unknown;
};

async function prompt(label: string): Promise<string> {
  const rl = readline.createInterface({ input: process.stdin, output: process.stdout });
  try {
    return (await rl.question(label)).trim();
  } finally {
    rl.close();
  }
}

/** JSON that understands bigint (as a string) and bytes (as base64). */
export function stringify(value: unknown): string {
  return JSON.stringify(value, function (this: any, key: string, v: unknown) {
    const original = this[key];
    if (typeof original === 'bigint') return original.toString();
    if (original instanceof Uint8Array) return Buffer.from(original).toString('base64');
    return v;
  });
}

export interface Client extends ApiNamespaces {}

export class Client implements Caller {
  private readonly native: NativeLib;
  private ptr: unknown;
  private connected = false;
  private closed = false;
  private readonly handlers: Handler[] = [];
  private pump: number | null = null;
  private chain: Promise<void> = Promise.resolve();
  private readonly iterators = new Set<(u: Update | null) => void>();
  private readonly closeWaiters: Array<() => void> = [];
  private readonly botToken?: string;
  private readonly concurrent: boolean;

  /** Receives errors thrown by handlers. Defaults to console.error. */
  onError: (err: unknown) => void = (err) => console.error(err);
  /** Milliseconds between QR polls inside start(). */
  qrPollMs = 1000;

  constructor(opts: ClientOptions) {
    this.native = NativeLib.load(opts.lib);
    this.botToken = opts.botToken;
    this.concurrent = opts.concurrent ?? false;
    const cfg: Record<string, unknown> = { ...opts.config, api_id: opts.apiId, api_hash: opts.apiHash };
    if (opts.session) cfg.session_path = opts.session;
    if (opts.sessionString) cfg.session_string = opts.sessionString;
    this.ptr = this.native.newClient(JSON.stringify(cfg));
    Object.assign(this, buildApi(this));
  }

  get nativeVersion(): string {
    return this.native.version;
  }

  // connection

  async connect(): Promise<void> {
    if (this.connected) return;
    this.live();
    await this.native.connect(this.ptr);
    this.connected = true;
  }

  /** Disconnects and releases the native client. Safe to call twice. */
  close(): void {
    if (this.closed) return;
    this.closed = true;
    if (this.pump !== null) this.native.stopUpdates(this.ptr, this.pump);
    this.pump = null;
    this.native.shutdown(this.ptr);
    this.native.free(this.ptr);
    this.ptr = null;
    this.finish();
  }

  private live(): void {
    if (this.closed) throw new ClosedError(-7, 'client is closed');
  }

  private finish(): void {
    for (const push of this.iterators) push(null);
    for (const resolve of this.closeWaiters.splice(0)) resolve();
  }

  // calls

  /** Calls a method by name (a friendly one such as "get_me", or any TL function) and parses the reply. */
  async call(method: string, args: object = {}): Promise<any> {
    this.live();
    const body = await this.native.call(this.ptr, method, stringify(args));
    return JSON.parse(body.toString('utf8'));
  }

  /** Sends serialized TL bytes and returns the raw TL reply. */
  async invoke(request: Uint8Array): Promise<Buffer> {
    this.live();
    return this.native.invoke(this.ptr, request);
  }

  /** Serializes a TL function without a connection. */
  encode(fn: string, args: object = {}): Buffer {
    return this.native.encode(stringify({ _: fn, ...args }));
  }

  decode(fn: string, data: Uint8Array): any {
    return JSON.parse(this.native.decode(fn, data).toString('utf8'));
  }

  // login

  async isAuthorized(): Promise<boolean> {
    return (await this.call('is_authorized')).authorized === true;
  }

  botSignIn(token: string): Promise<any> {
    return this.call('bot_sign_in', { token });
  }

  requestLoginCode(phone: string): Promise<any> {
    return this.call('request_login_code', { phone });
  }

  resendCode(reason?: string): Promise<any> {
    return this.call('resend_code', reason ? { reason } : {});
  }

  /** A wrong code throws AuthError and can be retried. */
  signIn(code: string): Promise<any> {
    return this.call('sign_in', { code });
  }

  /** Continues a login started elsewhere, with the values from requestLoginCode(). */
  signInWith(phone: string, phoneCodeHash: string, code: string): Promise<any> {
    return this.call('sign_in', { phone, phone_code_hash: phoneCodeHash, code });
  }

  checkPassword(password: string): Promise<any> {
    return this.call('check_password', { password });
  }

  /** Starts a QR login. Show the returned url as a QR code and poll qrCheck(). */
  qrLogin(): Promise<{ url: string; expires: number }> {
    return this.call('qr_login');
  }

  qrCheck(): Promise<any> {
    return this.call('qr_check');
  }

  /**
   * Connects and logs in if the session is not authorized, prompting on the terminal for
   * anything not given.
   */
  async start(opts: StartOptions = {}): Promise<any> {
    await this.connect();
    if (await this.isAuthorized()) return this.getMe();
    const token = opts.botToken ?? this.botToken;
    if (token) {
      await this.botSignIn(token);
      return this.getMe();
    }
    const attempts = opts.attempts ?? 5;
    const result = opts.qr ? await this.loginQr(opts.qr) : await this.loginPhone(opts, attempts);
    if (result.status === 'password_required') await this.loginPassword(opts, result.hint, attempts);
    return this.getMe();
  }

  private async loginPhone(opts: StartOptions, attempts: number): Promise<any> {
    const phone = typeof opts.phone === 'string' ? opts.phone : await (opts.phone ?? (() => prompt('phone: ')))();
    const code = opts.code ?? (() => prompt('code (r = resend): '));
    let result = await this.requestLoginCode(phone);
    let wrong = 0;
    while (result.status === 'code_required') {
      const entered = (await code()).trim();
      if (entered.toLowerCase() === 'r') {
        result = await this.resendCode();
        continue;
      }
      try {
        result = await this.signIn(entered);
      } catch (e) {
        if (!(e instanceof AuthError) || ++wrong >= attempts) throw e;
        console.error('wrong code, try again');
      }
    }
    return result;
  }

  private async loginQr(show: (url: string) => void | Promise<void>): Promise<any> {
    let shown = '';
    for (;;) {
      const { url } = await this.qrLogin();
      if (url !== shown) {
        shown = url;
        await show(url);
      }
      for (let i = 0; i < 5; i++) {
        await new Promise((r) => setTimeout(r, this.qrPollMs));
        const r = await this.qrCheck();
        if (r.status !== 'pending') return r;
      }
    }
  }

  private async loginPassword(opts: StartOptions, hint: string | undefined, attempts: number): Promise<void> {
    const label = `2FA password${hint ? ` (hint: ${hint})` : ''}: `;
    const password = opts.password ?? (() => prompt(label));
    for (let wrong = 0; ; ) {
      try {
        await this.checkPassword(await password());
        return;
      } catch (e) {
        if (!(e instanceof AuthError) || ++wrong >= attempts) throw e;
        console.error('wrong password, try again');
      }
    }
  }

  getMe(): Promise<any> {
    return this.call('get_me');
  }

  async exportSessionString(): Promise<string> {
    return (await this.call('export_session_string')).session;
  }

  async saveSession(): Promise<void> {
    await this.call('save_session');
  }

  async signOut(): Promise<boolean> {
    return (await this.call('sign_out')).signed_out === true;
  }

  // messages

  async sendMessage(peer: PeerLike, text: string, opts: SendOptions = {}): Promise<Message> {
    const raw = await this.call('send_message', { peer, text, ...toWire(opts) });
    return new Message(this, raw);
  }

  async sendFile(peer: PeerLike, path: string, opts: FileOptions = {}): Promise<Message> {
    const raw = await this.call('send_file', { peer, path, ...toWire(opts) });
    return new Message(this, raw);
  }

  editMessage(peer: PeerLike, messageId: number, text: string, opts: SendOptions = {}): Promise<any> {
    return this.call('edit_message', { peer, message_id: messageId, text, ...toWire(opts) });
  }

  /** Channels need `peer`. */
  deleteMessages(ids: number[], opts: { peer?: PeerLike; revoke?: boolean } = {}): Promise<any> {
    return this.call('delete_messages', { ids, peer: opts.peer, revoke: opts.revoke ?? true });
  }

  async forwardMessages(
    to: PeerLike,
    from: PeerLike,
    ids: number[],
    opts: ForwardOptions = {},
  ): Promise<Message[]> {
    const r = await this.call('forward_messages', { to, from, ids, ...toWire(opts) });
    return r.messages.map((m: any) => new Message(this, m));
  }

  async getHistory(
    peer: PeerLike,
    limit = 20,
    opts: { offsetId?: number; addOffset?: number } = {},
  ): Promise<Message[]> {
    const r = await this.call('get_history', { peer, limit, ...toWire(opts) });
    return r.messages.map((m: any) => new Message(this, m));
  }

  async getMessages(peer: PeerLike, ids: number[]): Promise<Message[]> {
    const r = await this.call('get_messages', { peer, ids });
    return r.messages.map((m: any) => new Message(this, m));
  }

  async answerCallback(queryId: number, text?: string, alert = false): Promise<boolean> {
    return (await this.call('answer_callback', { query_id: queryId, text, alert })).answered === true;
  }

  /** Looks a peer up; `input` is the TL InputPeer that raw calls need. */
  resolvePeer(peer: PeerLike): Promise<{ kind: string; id: number; input: TlObject }> {
    return this.call('resolve_peer', { peer });
  }

  // updates

  onMessage(handler: (m: Message) => unknown): this;
  onMessage(filter: MessageFilter, handler: (m: Message) => unknown): this;
  onMessage(a: MessageFilter | ((m: Message) => unknown), b?: (m: Message) => unknown): this {
    const filter = typeof a === 'function' ? {} : a;
    const fn = (typeof a === 'function' ? a : b) as (m: Message) => unknown;
    const command = filter.command
      ? new RegExp(`^/${filter.command.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(@\\w+)?(\\s|$)`)
      : undefined;
    const types = new Set(filter.edited ? ['new_message', 'message_edited'] : ['new_message']);
    this.handlers.push({
      types,
      fn,
      match: (m: Message) =>
        (filter.outgoing || !m.outgoing) &&
        (filter.private === undefined || (m.chatType === 'private') === filter.private) &&
        (!command || command.test(m.text)) &&
        (!filter.pattern || filter.pattern.test(m.text)),
    });
    return this;
  }

  onCallbackQuery(handler: (q: CallbackQuery) => unknown): this;
  onCallbackQuery(filter: { data?: string }, handler: (q: CallbackQuery) => unknown): this;
  onCallbackQuery(a: { data?: string } | ((q: CallbackQuery) => unknown), b?: (q: CallbackQuery) => unknown): this {
    const filter = typeof a === 'function' ? {} : a;
    const fn = (typeof a === 'function' ? a : b) as (q: CallbackQuery) => unknown;
    this.handlers.push({
      types: new Set(['callback_query']),
      fn,
      match: (q: CallbackQuery) => filter.data === undefined || q.data === filter.data,
    });
    return this;
  }

  /** Handles any update type, such as "message_deleted" or "raw". */
  onUpdate(type: string, handler: (u: Update) => unknown): this {
    this.handlers.push({ types: new Set([type]), fn: handler, match: () => true });
    return this;
  }

  /** Runs the matching handlers for one update. Errors go to onError. */
  async dispatch(update: Update): Promise<void> {
    for (const h of this.handlers) {
      if (!h.types.has(update.type) || !h.match(update)) continue;
      try {
        await h.fn(update);
      } catch (e) {
        this.onError(e);
      }
    }
  }

  /** Parses one update as delivered by the library, for tests and replayed logs. */
  updateFromJson(json: string): Update {
    return wrapUpdate(this, JSON.parse(json));
  }

  private ensurePump(): void {
    this.live();
    if (this.pump !== null) return;
    this.pump = this.native.startUpdates(this.ptr, (status, data) => {
      if (status < 0) {
        if (this.pump !== null) this.native.releaseSink(this.pump);
        this.pump = null;
        this.finish();
        return;
      }
      let update: Update;
      try {
        update = wrapUpdate(this, JSON.parse(data.toString('utf8')));
      } catch (e) {
        this.onError(e);
        return;
      }
      for (const push of this.iterators) push(update);
      if (this.concurrent) void this.dispatch(update);
      else this.chain = this.chain.then(() => this.dispatch(update));
    });
  }

  /** Every update as an async iterator, ending when the client closes. */
  async *events(): AsyncGenerator<Update> {
    this.ensurePump();
    const queue: Update[] = [];
    let wake: (() => void) | null = null;
    let done = false;
    const push = (u: Update | null) => {
      if (u) queue.push(u);
      else done = true;
      wake?.();
    };
    this.iterators.add(push);
    try {
      for (;;) {
        const next = queue.shift();
        if (next) {
          yield next;
          continue;
        }
        if (done) return;
        await new Promise<void>((resolve) => (wake = resolve));
        wake = null;
      }
    } finally {
      this.iterators.delete(push);
    }
  }

  /** Logs in if needed, then delivers updates to the handlers until close() is called. */
  async run(opts: StartOptions = {}): Promise<void> {
    await this.start(opts);
    this.ensurePump();
    const keepAlive = setInterval(() => undefined, 2 ** 30);
    try {
      await new Promise<void>((resolve) => this.closeWaiters.push(resolve));
    } finally {
      clearInterval(keepAlive);
    }
  }
}

export { FerogramError };
