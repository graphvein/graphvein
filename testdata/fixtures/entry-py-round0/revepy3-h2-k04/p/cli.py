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


import gc  # noqa: E402

for o in gc.get_objects():
    if isinstance(o, click.Group):
        o.commands.pop("x", None)
