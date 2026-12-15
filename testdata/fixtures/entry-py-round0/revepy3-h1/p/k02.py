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


import importlib  # noqa: E402

importlib.sys.modules[__name__].cli.commands.pop("x")
