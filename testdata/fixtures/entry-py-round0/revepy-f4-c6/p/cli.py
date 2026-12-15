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


GROUPS = [cli]
for g in GROUPS:
    g.commands.pop("x")
