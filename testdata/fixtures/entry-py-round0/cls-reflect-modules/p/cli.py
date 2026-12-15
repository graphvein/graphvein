import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")


@cli.command("b")
def b():
    print("ran b")
