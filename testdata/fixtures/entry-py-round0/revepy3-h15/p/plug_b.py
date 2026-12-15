import sys

if sys.version_info >= (3, 8):
    from p.k11b import cli
else:
    from p.cli2 import cli

cli.commands.pop("x")
