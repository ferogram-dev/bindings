#!/usr/bin/env python3
"""Check that a native library is the one this repository was generated for.

    check_native.py /path/to/libferogram_ffi.so

The version must equal NATIVE_VERSION, the ABI version must equal the header's FG_ABI_VERSION,
and the Telegram layer must equal the layer in schema/schema.json.
"""
import ctypes
import json
import re
import sys
from pathlib import Path

root = Path(__file__).resolve().parent.parent


class Buf(ctypes.Structure):
    _fields_ = [("data", ctypes.POINTER(ctypes.c_uint8)), ("len", ctypes.c_size_t), ("cap", ctypes.c_size_t)]


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    lib = ctypes.CDLL(sys.argv[1])
    lib.fg_version.restype = ctypes.c_char_p
    lib.fg_abi_version.restype = ctypes.c_uint32
    lib.fg_client_new.argtypes = [ctypes.c_char_p, ctypes.POINTER(ctypes.c_void_p)]
    lib.fg_call.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_char_p, ctypes.POINTER(Buf)]
    lib.fg_client_free.argtypes = [ctypes.c_void_p]
    lib.fg_buf_free.argtypes = [ctypes.POINTER(Buf)]

    version = lib.fg_version().decode()
    wanted = (root / "NATIVE_VERSION").read_text().strip()
    abi = int(re.search(r"#define\s+FG_ABI_VERSION\s+(\d+)", (root / "include" / "ferogram.h").read_text()).group(1))
    handle = ctypes.c_void_p()
    lib.fg_client_new(b'{"api_id":1,"api_hash":"x"}', ctypes.byref(handle))
    out = Buf()
    lib.fg_call(handle, b"tl_info", b"{}", ctypes.byref(out))
    layer = json.loads(ctypes.string_at(out.data, out.len))["layer"]
    lib.fg_buf_free(ctypes.byref(out))
    lib.fg_client_free(handle)
    schema_layer = json.loads((root / "schema" / "schema.json").read_text())["layer"]

    problems = []
    if version != wanted:
        problems.append(f"library is {version}, NATIVE_VERSION says {wanted}")
    if lib.fg_abi_version() != abi:
        problems.append(f"library ABI is {lib.fg_abi_version()}, include/ferogram.h says {abi}")
    if layer != schema_layer:
        problems.append(f"library is on layer {layer}, schema/schema.json is layer {schema_layer}")
    if problems:
        sys.exit("\n".join(problems))
    print(f"native library ok: ferogram-ffi {version}, ABI {abi}, layer {layer}")


if __name__ == "__main__":
    main()
