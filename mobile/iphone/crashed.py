"""Says why the app closed by itself in the simulator: the Mac keeps a report of each crash, and the app itself says nothing.
   crashed.py <the folder the reports are in>"""
import json
import pathlib
import sys


def why(text):
    """What ended it, and where each thread that matters was. The first line of a report is about the report."""
    said = json.loads(text.split("\n", 1)[1])
    end, images = said.get("exception") or {}, said.get("usedImages") or []
    lines = [f"CRASH {end.get('type')} {end.get('signal')} {end.get('subtype', '')} {json.dumps(said.get('termination') or {})[:300]} {json.dumps(said.get('asi') or {})[:600]}"]
    for n, t in enumerate(said.get("threads") or []):
        if t.get("triggered"):
            lines.append(f"CRASH thread {n} {t.get('name') or t.get('queue') or ''}")
            for f in (t.get("frames") or [])[:30]:
                at = f.get("imageIndex", -1)
                lines.append(f"CRASH   {images[at].get('name') if 0 <= at < len(images) else '?'} {f.get('symbol') or hex(f.get('imageOffset', 0))}")
    return lines


if __name__ == "__main__":
    for one in sorted(pathlib.Path(sys.argv[1]).glob("Studio*.ips"), key=lambda p: p.stat().st_mtime)[-3:]:
        print(f"CRASH {one.name}")
        try:
            print("\n".join(why(one.read_text())))
        except (ValueError, IndexError, KeyError, TypeError) as e:
            print(f"CRASH this report can't be read: {e!r}")
