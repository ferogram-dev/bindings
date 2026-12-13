"""Shared by the generators: reads schema.json and holds the conventions they all follow."""
import json
from pathlib import Path

# Parameters that default to 0 when the caller leaves them out, because almost every call uses 0.
ZERO_DEFAULT = {"hash", "offset_id", "offset_date", "add_offset", "max_id", "min_id",
                "offset", "min_date", "max_date"}

# Parameters the library fills in itself.
SKIP = {"random_id"}

DEFAULT_SCHEMA = Path(__file__).resolve().parent.parent / "schema" / "schema.json"


def load_schema(path=DEFAULT_SCHEMA):
    """Reads a schema.json published with a ferogram-ffi release."""
    try:
        data = json.loads(Path(path).read_text(encoding="utf-8"))
    except FileNotFoundError:
        raise SystemExit(f"{path} not found; run scripts/fetch_native.sh and scripts/sync.sh first")
    for key in ("layer", "functions", "constructors", "types"):
        if key not in data:
            raise SystemExit(f"{path} has no '{key}'; is it a ferogram schema.json?")
    return data
