import re


class FerogramError(Exception):
    def __init__(self, code, message, rpc_code=0):
        super().__init__(message)
        self.code = code
        self.message = message
        self.rpc_code = rpc_code

    def __str__(self):
        return f"{self.message} (code {self.code}, rpc {self.rpc_code})"


class RpcError(FerogramError):
    @property
    def flood_wait(self):
        m = re.search(r"FLOOD_WAIT\D*(\d+)", self.message)
        return int(m.group(1)) if m else None


class AuthError(FerogramError):
    pass


class NotConnectedError(FerogramError):
    pass


class ClosedError(FerogramError):
    pass


_BY_CODE = {-3: RpcError, -9: AuthError, -6: NotConnectedError, -7: ClosedError}


def make_error(code, message, rpc_code=0):
    return _BY_CODE.get(code, FerogramError)(code, message, rpc_code)
