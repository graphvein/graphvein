import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")


import p.cmds  # noqa: E402,F401
