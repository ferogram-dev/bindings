export class FerogramError extends Error {
  constructor(
    readonly code: number,
    message: string,
    readonly rpcCode: number = 0,
  ) {
    super(message);
    this.name = new.target.name;
  }
}

/** Telegram rejected the request. */
export class RpcError extends FerogramError {
  /** Seconds Telegram asked us to wait, for FLOOD_WAIT errors. */
  get floodWait(): number | undefined {
    const m = /FLOOD_WAIT\D*(\d+)/.exec(this.message);
    return m ? Number(m[1]) : undefined;
  }
}

/** Wrong code or password, or sign-up required. Wrong codes can be retried. */
export class AuthError extends FerogramError {}

export class NotConnectedError extends FerogramError {}

/** The client was closed. */
export class ClosedError extends FerogramError {}

export function makeError(code: number, message: string, rpcCode = 0): FerogramError {
  switch (code) {
    case -3:
      return new RpcError(code, message, rpcCode);
    case -9:
      return new AuthError(code, message, rpcCode);
    case -6:
      return new NotConnectedError(code, message, rpcCode);
    case -7:
      return new ClosedError(code, message, rpcCode);
    default:
      return new FerogramError(code, message, rpcCode);
  }
}
