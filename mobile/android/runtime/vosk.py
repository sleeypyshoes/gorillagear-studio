"""The speech recogniser for Python on a phone.

The usual `vosk` package has nothing ready-made for Android, but Vosk's own Android library offers the same C functions.
This calls them with Python's ctypes, and offers what the suite's apps use of `vosk`, under the same names.
"""

from __future__ import annotations

import ctypes
import os

_c = ctypes.CDLL(os.environ.get("GORILLAGEAR_VOSK", "libvosk.so") or None)     # empty: it is part of the program itself, on an iPhone


def _function(name, result, *arguments):
    f = getattr(_c, "vosk_" + name)
    f.restype, f.argtypes = result, arguments
    return f


_P, _S, _I, _F = ctypes.c_void_p, ctypes.c_char_p, ctypes.c_int, ctypes.c_float
_model_new = _function("model_new", _P, _S)
_model_free = _function("model_free", None, _P)
_model_find_word = _function("model_find_word", _I, _P, _S)
_new = _function("recognizer_new", _P, _P, _F)
_new_grm = _function("recognizer_new_grm", _P, _P, _F, _S)
_free = _function("recognizer_free", None, _P)
_set_words = _function("recognizer_set_words", None, _P, _I)
_set_partial_words = _function("recognizer_set_partial_words", None, _P, _I)
_set_max_alternatives = _function("recognizer_set_max_alternatives", None, _P, _I)
_accept = _function("recognizer_accept_waveform", _I, _P, _S, _I)
_result = _function("recognizer_result", _S, _P)
_partial = _function("recognizer_partial_result", _S, _P)
_final = _function("recognizer_final_result", _S, _P)
_reset = _function("recognizer_reset", None, _P)
_log_level = _function("set_log_level", None, _I)


def SetLogLevel(level: int) -> None:
    _log_level(level)


class Model:
    def __init__(self, model_path: str) -> None:
        self._handle = _model_new(os.fsencode(model_path))
        if not self._handle:
            raise Exception("Failed to create a model")     # as the usual package says it

    def __del__(self) -> None:
        if getattr(self, "_handle", None):
            _model_free(self._handle)

    def vosk_model_find_word(self, word: str) -> int:
        return _model_find_word(self._handle, word.encode())


class KaldiRecognizer:
    def __init__(self, model: Model, rate: float, grammar: str | None = None) -> None:
        self._model = model         # kept for as long as this needs it
        self._handle = _new(model._handle, rate) if grammar is None else _new_grm(model._handle, rate, grammar.encode())
        if not self._handle:
            raise Exception("Failed to create a recognizer")

    def __del__(self) -> None:
        if getattr(self, "_handle", None):
            _free(self._handle)

    def SetWords(self, on: bool) -> None:
        _set_words(self._handle, 1 if on else 0)

    def SetPartialWords(self, on: bool) -> None:
        _set_partial_words(self._handle, 1 if on else 0)

    def SetMaxAlternatives(self, most: int) -> None:
        _set_max_alternatives(self._handle, most)

    def AcceptWaveform(self, data: bytes) -> int:
        took = _accept(self._handle, bytes(data), len(data))
        if took < 0:
            raise Exception("Failed to process waveform")
        return took

    def Result(self) -> str:
        return _result(self._handle).decode("utf-8")

    def PartialResult(self) -> str:
        return _partial(self._handle).decode("utf-8")

    def FinalResult(self) -> str:
        return _final(self._handle).decode("utf-8")

    def Reset(self) -> None:
        _reset(self._handle)
