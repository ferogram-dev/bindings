"""Bundle a native library into the package and build a platform wheel.

    FEROGRAM_LIB_PATH=/path/to/libferogram_ffi.so python3 build_wheel.py [plat-tag]
"""
import os
import shutil
import subprocess
import sys
from pathlib import Path

here = Path(__file__).parent
lib = Path(os.environ["FEROGRAM_LIB_PATH"])
dest = here / "ferogram_ffi" / "_lib"
shutil.rmtree(dest, ignore_errors=True)
dest.mkdir()
shutil.copy(lib, dest / lib.name)

cmd = [sys.executable, "-m", "build", "--wheel", "--no-isolation", "--outdir", str(here / "dist")]
if len(sys.argv) > 1:
    cmd.append(f"--config-setting=--build-option=--plat-name={sys.argv[1]}")
subprocess.run(cmd, cwd=here, check=True)
shutil.rmtree(dest, ignore_errors=True)
