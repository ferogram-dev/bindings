#!/usr/bin/env python3
"""Write schema.json from a built library, for working against an unreleased ferogram-ffi.

    dump_schema.py /path/to/libferogram_ffi.so [schema/schema.json]

Released versions ship the same file as an asset; prefer that one.
"""
import ctypes
import json
import sys
from pathlib import Path


class Buf(ctypes.Structure):
    _fields_ = [("data", ctypes.POINTER(ctypes.c_uint8)), ("len", ctypes.c_size_t), ("cap", ctypes.c_size_t)]


def main():
    if len(sys.argv) not in (2, 3):
        sys.exit(__doc__)
    dest = Path(sys.argv[2]) if len(sys.argv) == 3 else Path(__file__).resolve().parent.parent / "schema" / "schema.json"
    lib = ctypes.CDLL(sys.argv[1])
    lib.fg_client_new.argtypes = [ctypes.c_char_p, ctypes.POINTER(ctypes.c_void_p)]
    lib.fg_call.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_char_p, ctypes.POINTER(Buf)]
    lib.fg_client_free.argtypes = [ctypes.c_void_p]
    lib.fg_buf_free.argtypes = [ctypes.POINTER(Buf)]
    handle = ctypes.c_void_p()
    if lib.fg_client_new(b'{"api_id":1,"api_hash":"x"}', ctypes.byref(handle)) < 0:
        sys.exit("fg_client_new failed")
    out = Buf()
    if lib.fg_call(handle, b"tl_schema", b"{}", ctypes.byref(out)) < 0:
        sys.exit("tl_schema failed")
    schema = json.loads(ctypes.string_at(out.data, out.len))
    lib.fg_buf_free(ctypes.byref(out))
    lib.fg_client_free(handle)
    dest.write_text(json.dumps(schema, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"{dest}: layer {schema['layer']}, {len(schema['functions'])} functions")


if __name__ == "__main__":
    main()
