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


import p.test_hooks  # noqa: E402,F401
