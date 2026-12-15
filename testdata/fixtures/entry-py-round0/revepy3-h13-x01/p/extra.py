import click


@click.command()
@click.option("--n", nargs=-1)
def bad(n):
    print("ran bad")
