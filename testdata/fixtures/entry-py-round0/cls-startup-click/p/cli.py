import click


@click.group(chain=True)
@click.argument("name", required=False)
def cli(name):
    pass


@cli.command("a")
def a():
    print("ran a")
