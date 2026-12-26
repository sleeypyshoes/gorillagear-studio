"""The phone's microphones and speaker, for Python.

`sounddevice` has nothing for phones, and only the app itself may ask Android for the microphone. So the app (SoundDoor.kt,
or SoundDoor.swift on an iPhone) opens it, and hands the sound to this over a socket that only this app can use. What the suite uses of `sounddevice` is
here under the same names; nothing else is.

One connection is one question: a line of JSON, answered with a line of JSON. For sound, the 16-bit samples follow.
"""

from __future__ import annotations

import ctypes
import json
import os
import socket
import threading
from typing import Any

import numpy as np

DOOR = os.environ.get("GORILLAGEAR_SOUND", "")       # "program" on an iPhone, where Python is part of the app
PATIENCE = 15.0         # seconds to open a microphone in: a busy phone can take more than 5


class PortAudioError(Exception):
    """What went wrong with the sound, under the name the apps look for."""


class CallbackFlags:
    def __init__(self, lost: bool = False) -> None:
        self.input_overflow = lost

    def __bool__(self) -> bool:
        return self.input_overflow


def _ask(question: dict[str, Any]) -> tuple[socket.socket, dict[str, Any]]:
    """The app's answer, and the socket the sound goes over."""
    if not DOOR:
        raise PortAudioError("There is no sound here: the app didn't start this")
    if DOOR == "program":
        end = ctypes.CDLL(None).StudioSoundDoor()
        if end < 0:
            raise PortAudioError("The app has no sound for this")
        s = socket.socket(fileno=end)
    else:
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    try:
        s.settimeout(PATIENCE)
        if DOOR != "program":
            s.connect("\0" + DOOR)
        s.sendall(json.dumps(question).encode() + b"\n")
        line = b""
        while not line.endswith(b"\n"):
            more = s.recv(1)
            if not more:
                raise PortAudioError("The app closed the sound")
            line += more
        answer = json.loads(line)
        if "error" in answer:
            raise PortAudioError(answer["error"])
        return s, answer
    except (OSError, ValueError) as e:
        s.close()
        raise PortAudioError(f"No answer about the sound: {e}") from e
    except PortAudioError:
        s.close()
        raise


_devices: list[dict[str, Any]] | None = None


def _look() -> list[dict[str, Any]]:
    global _devices
    if _devices is None:
        s, answer = _ask({"do": "list"})
        s.close()
        _devices = [{"name": d["name"], "index": i, "hostapi": 0, "id": d["id"],
                     "max_input_channels": d["in"], "max_output_channels": d["out"], "default_samplerate": float(d["rate"]),
                     "default_low_input_latency": 0.02, "default_high_input_latency": 0.1,
                     "default_low_output_latency": 0.02, "default_high_output_latency": 0.1}
                    for i, d in enumerate(answer["devices"])]
    return _devices


def _initialize() -> None:
    global _devices
    _devices = None


_terminate = _initialize


def _first(way: str) -> int:
    return next((d["index"] for d in _look() if d[way]), -1)


class _Default:
    @property
    def device(self) -> tuple[int, int]:
        return _first("max_input_channels"), _first("max_output_channels")


default = _Default()


def query_hostapis(index: int | None = None) -> Any:
    try:
        first = default.device
    except PortAudioError:
        first = (-1, -1)
    api = {"name": "Phone", "devices": list(range(len(_devices or []))), "default_input_device": first[0], "default_output_device": first[1]}
    return api if index is not None else (api,)


def query_devices(device: int | str | None = None, kind: str | None = None) -> Any:
    found = _look()
    if device is None and kind is None:
        return list(found)
    way = {"input": "max_input_channels", "output": "max_output_channels"}.get(kind or "")
    if isinstance(device, str):
        device = next((d["index"] for d in found if device.lower() in d["name"].lower()), -1)
    if device is None:
        device = _first(way or "max_input_channels")
    if not 0 <= device < len(found) or way and not found[device][way]:
        raise PortAudioError("There is no such microphone or speaker on this phone")
    return dict(found[device])


def check_input_settings(device: int | None = None, channels: int | None = None, dtype: Any = None, samplerate: float | None = None) -> None:
    info = query_devices(device, "input")
    if channels and channels > info["max_input_channels"]:
        raise PortAudioError("Invalid number of channels")



class RawInputStream:
    """The microphone: `callback(data, frames, time, status)` for each block, from a thread of its own."""

    def __init__(self, samplerate: float, blocksize: int, device: int | None = None, dtype: Any = "int16", channels: int = 1,
                 callback: Any = None, **_: Any) -> None:
        self.samplerate, self.blocksize, self.channels, self.dtype = float(samplerate), int(blocksize), int(channels), np.dtype(dtype)
        self._callback, self._running = callback, False
        # Opened now, not at start(): a rate the phone can't do is found out while there is another to try
        self._socket, answer = _ask({"do": "listen", "rate": int(samplerate), "channels": self.channels, "block": self.blocksize,
                                     "device": query_devices(device, "input")["id"]})
        self.latency = float(answer.get("latency", 0.0))
        self._thread: threading.Thread | None = None

    @property
    def active(self) -> bool:
        return self._running and self._thread is not None and self._thread.is_alive()

    def start(self) -> None:
        if self._running:
            return
        self._running = True
        self._thread = threading.Thread(target=self._listen, name="microphone", daemon=True)
        self._thread.start()

    def _listen(self) -> None:
        size = self.blocksize * self.channels * 2
        try:
            self._socket.settimeout(None)
            self._socket.sendall(b"go\n")
            while self._running:
                block = bytearray()
                while len(block) < size:
                    more = self._socket.recv(size - len(block))
                    if not more:
                        return
                    block += more
                data = bytes(block) if self.dtype == np.int16 else (np.frombuffer(block, "<i2").astype(self.dtype) / 32768).tobytes()
                self._callback(data, self.blocksize, None, CallbackFlags())
        except OSError:
            pass                    # closed, by either side
        finally:
            self._running = False

    def stop(self) -> None:
        self._running = False
        try:
            self._socket.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass
        if self._thread and self._thread is not threading.current_thread():
            self._thread.join(2)

    abort = stop

    def close(self) -> None:
        self.stop()
        self._socket.close()


InputStream = RawInputStream


class RawOutputStream:
    """The speaker, or whatever the phone plays through now."""

    def __init__(self, samplerate: float, channels: int = 1, dtype: Any = "int16", latency: Any = 0.1, device: int | None = None, **_: Any) -> None:
        if np.dtype(dtype) != np.int16:
            raise PortAudioError("Only 16-bit sound can be played here")
        self._socket, _answer = _ask({"do": "play", "rate": int(samplerate), "channels": int(channels),
                                      "latency": latency if isinstance(latency, (int, float)) else 0.1})
        self._socket.settimeout(None)

    def start(self) -> None:
        pass

    def write(self, data: Any) -> None:
        try:
            self._socket.sendall(bytes(data))
        except OSError as e:
            raise PortAudioError(f"The sound stopped: {e}") from e

    def stop(self) -> None:
        """Waits for the last of it to be heard: the app closes its end then."""
        try:
            self._socket.shutdown(socket.SHUT_WR)
            while self._socket.recv(64):
                pass
        except OSError:
            pass

    def close(self) -> None:
        self._socket.close()


def get_portaudio_version() -> tuple[int, str]:
    return 0, "the phone's own sound"
