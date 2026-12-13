"""Locate the native library."""

import ctypes.util
import os
import sys
from pathlib import Path


def _file_name():
    if sys.platform.startswith("win"):
        return "ferogram_ffi.dll"
    if sys.platform == "darwin":
        return "libferogram_ffi.dylib"
    return "libferogram_ffi.so"


def find_library():
    env = os.environ.get("FEROGRAM_LIB")
    if env:
        return env
    bundled = Path(__file__).parent / "_lib" / _file_name()
    if bundled.exists():
        return str(bundled)
    found = ctypes.util.find_library("ferogram_ffi")
    if found:
        return found
    raise FileNotFoundError(
        f"{_file_name()} not found; set FEROGRAM_LIB to its full path"
    )
