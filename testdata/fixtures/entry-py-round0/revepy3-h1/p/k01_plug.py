import __main__

g = getattr(__main__, "cli", None)
if g is not None:
    g.commands.pop("x", None)
