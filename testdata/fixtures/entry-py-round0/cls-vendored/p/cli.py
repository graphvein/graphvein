import click


@click.group()
def cli():
    pass


@cli.command("x")
def first():
    print("ran first")
