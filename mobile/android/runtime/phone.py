"""Starts PiPrompter or Multicam on a phone:   python3 phone.py piprompter|multicam <the folder its code is in>

The app (Runtime.kt) starts this, and says in the environment where everything is. It does what each app's own installer
does on a computer, without a window: the phone app shows the pages.
"""

from __future__ import annotations

import os
import sys
from pathlib import Path

import door


def piprompter() -> None:
    import start        # its installed app's own start
    folder = start.home()
    folder.mkdir(parents=True, exist_ok=True)
    os.chdir(folder)
    start.first_settings()
    from autocue.main import main
    sys.argv = ["piprompter"]
    main()


def multicam() -> None:
    import runpy
    sys.argv = ["multicam", "--config", str(Path.home() / ".multicam" / "config.json")]
    runpy.run_module("multicam", run_name="__main__", alter_sys=True)


if __name__ == "__main__":
    which, code = sys.argv[1:3]
    door.install()
    sys.path[0] = code
    {"piprompter": piprompter, "multicam": multicam}[which]()
