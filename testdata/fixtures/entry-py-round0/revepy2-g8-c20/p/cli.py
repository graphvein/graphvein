import click


@click.group()
def cli():
    pass


@cli.command("x")
def first():
    print("ran first")



@cli.command("y")
@click.option("--n", nargs=-1)
def second(n):
    print("ran second")
