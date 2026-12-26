"""Finds modules' compiled parts where Android keeps an app's libraries: numpy.linalg.lapack_lite is libpy.numpy.linalg.lapack_lite.so there."""

import importlib.machinery
import importlib.util
import os
import sys

FOLDER = os.environ.get("GORILLAGEAR_LIBS", "")


class Finder:
    @staticmethod
    def find_spec(name, path=None, target=None):
        file = f"{FOLDER}/libpy.{name}.so"
        if not os.path.exists(file):
            return None
        return importlib.util.spec_from_file_location(name, file, loader=importlib.machinery.ExtensionFileLoader(name, file))


def install():
    if FOLDER and Finder not in sys.meta_path:
        sys.meta_path.append(Finder)        # after the usual ones
