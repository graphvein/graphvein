import sys


def flip():
    sys._getframe(1).f_globals["X"] = "x_two"
