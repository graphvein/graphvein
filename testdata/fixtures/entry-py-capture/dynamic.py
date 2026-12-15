import importlib
import gc
import sys

import click

cli = click.Group()
exec("cli.add_command(x)")
eval(source, {"cli": cli})
exec(code, globals())
getattr(cli, name)(command)
getattr(cli, "add_command")(command)
setattr(sys.modules[__name__], "cli", other)
globals()["cli"] = other
vars(module)[key] = value
del sys.modules["p.cli"]
importlib.import_module("p.plugins." + name)
plugin = __import__("p.plugin")
importlib.reload(module)
frame = sys._getframe(1)
frame.f_globals["cli"] = other
gc.get_objects()
Command = type("Command", (click.Command,), {"name": "x"})
cli.__dict__["commands"] = {}
compile("x", "f", "exec")
__path__.append("/elsewhere")


def __getattr__(name):
    return click.Group(name=name)
