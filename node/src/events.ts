import type { Client } from './client';
import type { PeerLike } from './caller';

export interface Button {
  text: string;
  /** Callback data, up to 64 bytes. */
  data?: string;
  url?: string;
  webApp?: string;
  copyText?: string;
}

export const Button = {
  callback: (text: string, data: string): Button => ({ text, data }),
  url: (text: string, url: string): Button => ({ text, url }),
  webApp: (text: string, url: string): Button => ({ text, webApp: url }),
  copyText: (text: string, copyText: string): Button => ({ text, copyText }),
};

export interface SendOptions {
  replyTo?: number;
  silent?: boolean;
  noWebpage?: boolean;
  noforwards?: boolean;
  /** Needs a library built with the parsers feature. */
  parseMode?: 'markdown' | 'html';
  buttons?: Button[][];
}

export interface FileOptions extends SendOptions {
  caption?: string;
  asPhoto?: boolean;
}

export interface ForwardOptions {
  silent?: boolean;
  dropAuthor?: boolean;
  dropMediaCaptions?: boolean;
  noforwards?: boolean;
  replyTo?: number;
}

/** Converts camelCase options to the names the library expects. */
export function toWire(opts: object | undefined): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(opts ?? {})) {
    if (value === undefined) continue;
    const wire = key.replace(/[A-Z]/g, (c) => '_' + c.toLowerCase());
    if (key === 'buttons') {
      out[wire] = (value as Button[][]).map((row) =>
        row.map((b) => toWire(b)),
      );
    } else {
      out[wire] = value;
    }
  }
  return out;
}

export class Update {
  constructor(
    readonly client: Client,
    /** The complete update as the library delivered it. */
    readonly raw: any,
  ) {}

  get type(): string {
    return this.raw.type;
  }
}

export class Message extends Update {
  get id(): number {
    return this.raw.id;
  }
  get chatId(): number {
    return this.raw.chat_id;
  }
  get chatType(): string | undefined {
    return this.raw.chat_type ?? undefined;
  }
  get senderId(): number | undefined {
    return this.raw.sender_id ?? undefined;
  }
  get text(): string {
    return this.raw.text ?? '';
  }
  get date(): number {
    return this.raw.date;
  }
  get outgoing(): boolean {
    return Boolean(this.raw.outgoing);
  }

  /** Sends text in this chat, quoting this message. */
  reply(text: string, opts: SendOptions = {}): Promise<Message> {
    return this.client.sendMessage(this.chatId, text, { ...opts, replyTo: this.id });
  }

  /** Sends text in this chat without quoting. */
  respond(text: string, opts: SendOptions = {}): Promise<Message> {
    return this.client.sendMessage(this.chatId, text, opts);
  }

  edit(text: string, opts: SendOptions = {}): Promise<any> {
    return this.client.editMessage(this.chatId, this.id, text, opts);
  }

  delete(revoke = true): Promise<any> {
    return this.client.deleteMessages([this.id], { peer: this.chatId, revoke });
  }

  forwardTo(peer: PeerLike, opts: ForwardOptions = {}): Promise<Message[]> {
    return this.client.forwardMessages(peer, this.chatId, [this.id], opts);
  }
}

export class CallbackQuery extends Update {
  get queryId(): number {
    return this.raw.query_id;
  }
  get chatId(): number {
    return this.raw.chat_id;
  }
  get userId(): number {
    return this.raw.user_id;
  }
  get messageId(): number {
    return this.raw.message_id;
  }
  /** The button's callback data as text. */
  get data(): string | undefined {
    return this.raw.data?.text ?? undefined;
  }

  answer(text?: string, alert = false): Promise<boolean> {
    return this.client.answerCallback(this.queryId, text, alert);
  }

  edit(text: string, opts: SendOptions = {}): Promise<any> {
    return this.client.editMessage(this.chatId, this.messageId, text, opts);
  }
}

export function wrapUpdate(client: Client, raw: any): Update {
  switch (raw.type) {
    case 'new_message':
    case 'message_edited':
      return new Message(client, raw);
    case 'callback_query':
      return new CallbackQuery(client, raw);
    default:
      return new Update(client, raw);
  }
}
