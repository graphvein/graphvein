try:
    from p.k11a import cli
except ImportError:
    cli = None

cli.commands.pop("x")
