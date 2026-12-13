import * as fs from 'node:fs';
import * as path from 'node:path';
import koffi from 'koffi';
import { FerogramError, makeError } from './errors';

const FgBuf = koffi.struct('fg_buf', { data: 'uint8_t *', len: 'size_t', cap: 'size_t' });
const Callback = koffi.proto('void fg_callback(uintptr_t ud, int32_t status, const uint8_t *data, size_t len)');

const OP_BASE = 2 ** 32;

function libraryName(): string {
  if (process.platform === 'win32') return 'ferogram_ffi.dll';
  if (process.platform === 'darwin') return 'libferogram_ffi.dylib';
  return 'libferogram_ffi.so';
}

/** The library path: the argument, FEROGRAM_LIB, or the copy bundled under native/<platform>-<arch>/. */
export function findLibrary(explicit?: string): string {
  if (explicit) return explicit;
  if (process.env.FEROGRAM_LIB) return process.env.FEROGRAM_LIB;
  const bundled = path.join(__dirname, '..', 'native', `${process.platform}-${process.arch}`, libraryName());
  if (fs.existsSync(bundled)) return bundled;
  throw new Error(
    `${libraryName()} not found for ${process.platform}-${process.arch}; set FEROGRAM_LIB to its full path`,
  );
}

type Pointer = unknown;
type Pending = { resolve: (data: Buffer) => void; reject: (err: Error) => void };
export type UpdateSink = (status: number, data: Buffer) => void;

const cache = new Map<string, NativeLib>();

export class NativeLib {
  private readonly fn: Record<string, (...args: any[]) => any>;
  private readonly pending = new Map<number, Pending>();
  private readonly sinks = new Map<number, UpdateSink>();
  private nextOp = OP_BASE;
  private nextSink = 1;
  private readonly callback: unknown;
  private refs = 0;
  private timer: NodeJS.Timeout | null = null;

  /**
   * Replies arrive from threads Node does not know about, so while anything is outstanding a
   * timer keeps the event loop alive. Without it the process could exit before the reply.
   */
  private ref(): void {
    if (this.refs++ === 0) this.timer = setInterval(() => undefined, 2 ** 30);
  }

  private unref(): void {
    if (--this.refs === 0 && this.timer) {
      clearInterval(this.timer);
      this.timer = null;
    }
  }

  static load(libPath?: string): NativeLib {
    const file = findLibrary(libPath);
    let lib = cache.get(file);
    if (!lib) {
      lib = new NativeLib(file);
      cache.set(file, lib);
    }
    return lib;
  }

  private constructor(file: string) {
    const lib = koffi.load(file);
    const decl = (sig: string) => lib.func(sig);
    this.fn = {
      abi: decl('uint32_t fg_abi_version()'),
      version: decl('const char *fg_version()'),
      lastMessage: decl('const char *fg_last_error_message()'),
      lastRpc: decl('int32_t fg_last_rpc_code()'),
      bufFree: decl('void fg_buf_free(fg_buf *b)'),
      clientNew: decl('int32_t fg_client_new(const char *cfg, _Out_ void **out)'),
      shutdown: decl('int32_t fg_shutdown(void *c)'),
      clientFree: decl('void fg_client_free(void *c)'),
      connectAsync: decl('int32_t fg_connect_async(void *c, fg_callback *cb, uintptr_t ud)'),
      callAsync: decl('int32_t fg_call_async(void *c, const char *m, const char *a, fg_callback *cb, uintptr_t ud)'),
      invokeAsync: decl('int32_t fg_invoke_async(void *c, const uint8_t *req, size_t n, fg_callback *cb, uintptr_t ud)'),
      setUpdateCallback: decl('int32_t fg_set_update_callback(void *c, fg_callback *cb, uintptr_t ud)'),
      tlEncode: decl('int32_t fg_tl_encode(const char *json, _Out_ fg_buf *out)'),
      tlDecode: decl('int32_t fg_tl_decode(const char *fn, const uint8_t *data, size_t n, _Out_ fg_buf *out)'),
    };
    if (this.fn.abi() !== 1) {
      throw new Error(`library ABI is ${this.fn.abi()}, this binding needs 1`);
    }
    // One callback serves every operation and update pump; ud says which.
    this.callback = koffi.register(
      (ud: number | bigint, status: number, data: unknown, len: number | bigint) => this.onCallback(Number(ud), status, data, Number(len)),
      koffi.pointer(Callback),
    );
  }

  get version(): string {
    return this.fn.version();
  }

  private onCallback(ud: number, status: number, data: unknown, len: number): void {
    const bytes = data && len > 0 ? Buffer.from(new Uint8Array(koffi.view(data, len))) : Buffer.alloc(0);
    const sink = this.sinks.get(ud);
    if (sink) {
      sink(status, bytes);
      return;
    }
    const op = this.pending.get(ud);
    if (!op) return;
    this.pending.delete(ud);
    this.unref();
    if (status < 0) op.reject(this.asyncError(status, bytes));
    else op.resolve(bytes);
  }

  private asyncError(status: number, bytes: Buffer): FerogramError {
    try {
      const e = JSON.parse(bytes.toString('utf8'));
      return makeError(status, String(e.message ?? ''), Number(e.rpc_code ?? 0));
    } catch {
      return makeError(status, bytes.toString('utf8'));
    }
  }

  private syncError(rc: number): FerogramError {
    return makeError(rc, this.fn.lastMessage() ?? '', this.fn.lastRpc());
  }

  private takeBuf(buf: { data: unknown; len: number | bigint }): Buffer {
    try {
      return buf.data ? Buffer.from(new Uint8Array(koffi.view(buf.data, Number(buf.len)))) : Buffer.alloc(0);
    } finally {
      this.fn.bufFree(buf);
    }
  }

  newClient(configJson: string): Pointer {
    const out: unknown[] = [null];
    const rc = this.fn.clientNew(configJson, out);
    if (rc < 0) throw this.syncError(rc);
    return out[0];
  }

  shutdown(c: Pointer): void {
    this.fn.shutdown(c);
  }

  free(c: Pointer): void {
    this.fn.clientFree(c);
  }

  /** Starts an async operation and returns its result bytes. */
  private async op(start: (cb: unknown, ud: number) => number): Promise<Buffer> {
    const id = this.nextOp++;
    return new Promise<Buffer>((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ref();
      const rc = start(this.callback, id);
      if (rc < 0) {
        this.pending.delete(id);
        this.unref();
        reject(this.syncError(rc));
      }
    });
  }

  connect(c: Pointer): Promise<Buffer> {
    return this.op((cb, ud) => this.fn.connectAsync(c, cb, ud));
  }

  call(c: Pointer, method: string, argsJson: string): Promise<Buffer> {
    return this.op((cb, ud) => this.fn.callAsync(c, method, argsJson, cb, ud));
  }

  invoke(c: Pointer, request: Uint8Array): Promise<Buffer> {
    return this.op((cb, ud) => this.fn.invokeAsync(c, request, request.length, cb, ud));
  }

  /** Pushes updates to sink until [stopUpdates]. The sink also gets the final status -7 on close. */
  startUpdates(c: Pointer, sink: UpdateSink): number {
    const id = this.nextSink++;
    this.sinks.set(id, sink);
    this.ref();
    const rc = this.fn.setUpdateCallback(c, this.callback, id);
    if (rc < 0) {
      this.releaseSink(id);
      throw this.syncError(rc);
    }
    return id;
  }

  stopUpdates(c: Pointer, id: number): void {
    this.fn.setUpdateCallback(c, null, 0);
    this.releaseSink(id);
  }

  /** Forgets an update sink, for example after the library reported the client closed. */
  releaseSink(id: number): void {
    if (this.sinks.delete(id)) this.unref();
  }

  encode(functionJson: string): Buffer {
    const out: any = {};
    const rc = this.fn.tlEncode(functionJson, out);
    if (rc < 0) throw this.syncError(rc);
    return this.takeBuf(out);
  }

  decode(fn: string, data: Uint8Array): Buffer {
    const out: any = {};
    const rc = this.fn.tlDecode(fn, data, data.length, out);
    if (rc < 0) throw this.syncError(rc);
    return this.takeBuf(out);
  }
}
