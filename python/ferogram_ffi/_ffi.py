"""ctypes binding of the C ABI."""

import ctypes
import json

from ._lib import find_library
from .errors import make_error

FG_OK = 0
FG_TIMEOUT = 1
EXPECTED_ABI = 1


def check_abi(actual, expected=EXPECTED_ABI):
    if actual != expected:
        raise RuntimeError(
            f"library ABI is {actual}, this binding needs {expected}; use a matching ferogram-ffi release"
        )


class Buf(ctypes.Structure):
    _fields_ = [
        ("data", ctypes.POINTER(ctypes.c_uint8)),
        ("len", ctypes.c_size_t),
        ("cap", ctypes.c_size_t),
    ]


class Native:
    def __init__(self, path=None):
        lib = ctypes.CDLL(path or find_library())
        self.lib = lib
        c_void, c_char, c_int = ctypes.c_void_p, ctypes.c_char_p, ctypes.c_int32
        pbuf = ctypes.POINTER(Buf)
        sigs = {
            "fg_abi_version": ([], ctypes.c_uint32),
            "fg_version": ([], c_char),
            "fg_last_error_code": ([], c_int),
            "fg_last_rpc_code": ([], c_int),
            "fg_last_error_message": ([], c_char),
            "fg_buf_free": ([pbuf], None),
            "fg_client_new": ([c_char, ctypes.POINTER(c_void)], c_int),
            "fg_connect": ([c_void], c_int),
            "fg_shutdown": ([c_void], c_int),
            "fg_client_free": ([c_void], None),
            "fg_call": ([c_void, c_char, c_char, pbuf], c_int),
            "fg_invoke": ([c_void, c_char, ctypes.c_size_t, pbuf], c_int),
            "fg_next_update": ([c_void, ctypes.c_int64, pbuf], c_int),
            "fg_tl_encode": ([c_char, pbuf], c_int),
            "fg_tl_decode": ([c_char, c_char, ctypes.c_size_t, pbuf], c_int),
        }
        for name, (args, res) in sigs.items():
            fn = getattr(lib, name)
            fn.argtypes = args
            fn.restype = res
        check_abi(lib.fg_abi_version())

    def error(self, rc):
        lib = self.lib
        return make_error(rc, lib.fg_last_error_message().decode(), lib.fg_last_rpc_code())

    def check(self, rc):
        if rc < 0:
            raise self.error(rc)
        return rc

    def take_bytes(self, buf):
        try:
            return ctypes.string_at(buf.data, buf.len)
        finally:
            self.lib.fg_buf_free(ctypes.byref(buf))

    def take_json(self, buf):
        return json.loads(self.take_bytes(buf))
