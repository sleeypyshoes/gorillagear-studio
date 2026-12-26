"""Starting a program, on an iPhone: ffmpeg and ffprobe are part of the app there (../video/runner.c) and run inside it, looking
to PiPrompter as they always do. There are no other programs."""

from __future__ import annotations

import asyncio
import ctypes
import os
import shutil
import signal
import subprocess
import threading

TOOLS = ("ffmpeg", "ffprobe")
TELL = {signal.SIGSTOP: 1, signal.SIGCONT: 2, signal.SIGKILL: 3}       # anything else asks it to end
inside: ctypes.CDLL


class Program(subprocess.Popen):
    def _execute_child(self, args, executable, preexec_fn, close_fds, pass_fds, cwd, env, startupinfo, creationflags, shell,
                       p2cread, p2cwrite, c2pread, c2pwrite, errread, errwrite, *_rest) -> None:
        words = [args] if isinstance(args, (str, bytes, os.PathLike)) else list(args)
        tool = os.path.basename(os.fsdecode(words[0]))
        self._told = 0
        self._over = threading.Event()
        try:
            if shell or tool not in TOOLS:
                raise FileNotFoundError(2, "No such file or directory", os.fsdecode(words[0]))
            line = [tool.encode(), *map(os.fsencode, words[1:])]
            done, theirs = os.pipe()
            try:
                self._run = inside.video_start(len(line), (ctypes.c_char_p * len(line))(*line), p2cread, c2pwrite, errwrite, theirs)
            finally:
                os.close(theirs)
            self.pid = 1_000_000 + self._run        # no program's number
            self._child_created = True
            threading.Thread(target=self._ends, args=(done,), name=f"{tool} {self._run}", daemon=True).start()
        finally:
            self._close_pipe_fds(p2cread, p2cwrite, c2pread, c2pwrite, errread, errwrite)

    def _ends(self, done: int) -> None:
        with open(done, "rb") as said:
            code = int(said.read() or b"1")
        self.returncode = -self._told if self._told else code
        self._over.set()

    def poll(self):
        return self.returncode

    def _internal_poll(self, *_a, **_k):
        return self.returncode

    def _wait(self, timeout):
        if not self._over.wait(timeout):
            raise subprocess.TimeoutExpired(self.args, timeout)
        return self.returncode

    def send_signal(self, sig) -> None:
        if self.returncode is None and sig:
            if TELL.get(sig) not in (1, 2):
                self._told = int(sig)
            inside.video_tell(self._run, TELL.get(sig, 0))


class Watcher:
    """asyncio's own asks the system how a program ended."""

    def add_child_handler(self, pid, callback, transport) -> None:
        loop, program = asyncio.get_running_loop(), transport.get_extra_info("subprocess")

        def wait() -> None:
            code = program.wait()
            try:
                loop.call_soon_threadsafe(callback, pid, code, transport)
            except RuntimeError:
                pass        # the loop is closed: nobody is waiting

        threading.Thread(target=wait, daemon=True).start()


def install() -> None:
    global inside
    inside = ctypes.CDLL(os.environ["GORILLAGEAR_VIDEO"])
    subprocess._can_fork_exec = True
    subprocess.Popen = Program
    begin = asyncio.SelectorEventLoop.__init__

    def __init__(self, *a, **k) -> None:
        begin(self, *a, **k)
        self._watcher = Watcher()

    asyncio.SelectorEventLoop.__init__ = __init__
    which = shutil.which
    shutil.which = lambda cmd, *a, **k: cmd if cmd in TOOLS else which(cmd, *a, **k)
