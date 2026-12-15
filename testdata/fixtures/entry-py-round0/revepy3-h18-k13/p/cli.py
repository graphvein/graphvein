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


from importlib.metadata import entry_points  # noqa: E402

for ep in entry_points(group="p.plugins"):
    ep.load()
