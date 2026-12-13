/** Anything that can run a named method; the generated API is written against this. */
export interface Caller {
  call(method: string, args?: object): Promise<any>;
}

/** A TL object as JSON: the constructor name is under "_". */
export interface TlObject {
  _: string;
  [field: string]: any;
}

/** "@name", "me", a numeric id, a phone number, a t.me link, or a TL InputPeer object. */
export type PeerLike = string | number | bigint | TlObject;
