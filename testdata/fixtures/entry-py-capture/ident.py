import click as ｃｌｉｃｋ
from . import helpers
from .helpers import *
from ..parent.mod import (first as alias_first, second)

__all__ = ["cli", "run"]
__all__ += ["extra"]
__all__.append("more")

ｃｌｉ = ｃｌｉｃｋ.Group()
match = 1
case = match
type = "soft keyword as a name"
_ = ignored()


class Holder:
    __secret = 1
    names = [n for n in range(3)]
    values = [__secret for _ in range(1)]

    def method(self):
        return self.__secret


label = "a" "b" f"{ｃｌｉ!r:>{width}}" r"\n"
raw = b"bytes"
escaped = "\N{BULLET} é \x41 \101"
template = t"hello {name}"
counter = 0


def bump():
    global counter
    counter += 1
    del counter
