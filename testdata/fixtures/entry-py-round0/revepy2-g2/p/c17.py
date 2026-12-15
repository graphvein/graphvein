import click


@click.group()
def cli():
    pass


@cli.command("x")
def first():
    print("ran first")


@cli.command("y")
def second():
    print("ran second")


import sys  # noqa: E402

setattr(sys.modules[__name__], "cli", click.Group("cli"))
