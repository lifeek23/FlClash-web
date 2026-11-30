#!/usr/bin/env python3
"""Keep the upstream version intact and add this fork's monotonically bumped revision."""
import argparse
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parent.parent


def release_version(upstream, revision):
    upstream = upstream.removeprefix("v").split("+")[0]
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", upstream):
        raise ValueError(f"Expected a stable upstream version, got {upstream!r}")
    if not re.fullmatch(r"[1-9][0-9]*", str(revision)):
        raise ValueError("WEB_REVISION must be a positive integer")
    return f"{upstream}-web.{revision}"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("upstream")
    parser.add_argument("--revision", default=(ROOT / "WEB_REVISION").read_text().strip())
    args = parser.parse_args()
    print(release_version(args.upstream, args.revision))
