"""A stand-in for a modified click, written for this probe (not click's code).

It offers group(), Group.command() and a main that dispatches on
sys.argv; its add_command stores the name upper-cased, the one change the
probe needs.
"""
import sys


class Command:
    def __init__(self, name, callback):
        self.name, self.callback = name, callback

    def __call__(self, *args):
        return self.callback(*args)


class Group(Command):
    def __init__(self, name, callback):
        super().__init__(name, callback)
        self.commands = {}

    def add_command(self, cmd, name=None):
        self.commands[(name or cmd.name).upper()] = cmd

    def command(self, name=None):
        def deco(f):
            cmd = Command(name or f.__name__.lower().replace("_", "-"), f)
            self.add_command(cmd)
            return cmd
        return deco

    def __call__(self):
        args = sys.argv[1:]
        if self.callback:
            self.callback()
        if not args:
            sys.exit(0)
        cmd = self.commands.get(args[0])
        if cmd is None:
            print(f"Error: No such command {args[0]!r}.", file=sys.stderr)
            sys.exit(2)
        cmd.callback()
        sys.exit(0)


def group(name=None):
    def deco(f):
        return Group(name or f.__name__, f)
    return deco
