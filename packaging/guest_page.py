"""The guest's page for GORILLAGEAR's website, where an ordinary interview link opens (internal/hub/far.go).

    python packaging/guest_page.py <version> <folder>

It makes index.html, and what it needs in a folder named after the version, so that a browser never mixes two. The page goes on
working with older Studios: it asks them what they are, along the line in web/interview-far.js, which must stay as it is."""
import re
import shutil
import sys
from pathlib import Path

WEB = Path(__file__).parent.parent / "internal/hub/web"
FILES = ["guest.js", "interview-call.js", "interview-across.js", "interview-record.js", "interview-far.js", "vdoninja-sdk.min.js",
         "guest.css", "theme.css", "icon.svg", "fonts/inter.woff2", "fonts/jost.woff2"]
RULES = ("default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; font-src 'self'; media-src 'self' blob:; "
         "connect-src wss://wss.vdo.ninja https://turnservers.vdo.ninja; base-uri 'none'; form-action 'none'")


def make(version: str, folder: Path) -> None:
    if not re.fullmatch(r"\d+\.\d+\.\d+", version):
        sys.exit(f"Not a version: {version}")
    page = (WEB / "guest.html").read_text("utf-8").replace("/studio/", f"{version}/")
    head = '<meta charset="utf-8">\n'
    if page.count(head) != 1:
        sys.exit("guest.html has changed: its rules have nowhere to go")
    page = page.replace(head, f'{head}<meta http-equiv="Content-Security-Policy" content="{RULES}">\n<meta name="referrer" content="no-referrer">\n')
    for name in FILES:
        to = folder / version / name
        to.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(WEB / name, to)
    (folder / "index.html").write_text(page, "utf-8")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    make(sys.argv[1], Path(sys.argv[2]))
