import click


@click.group()
def cli():
    pass


@cli.command("x")
def xx():
    print("ran xx")



@cli.command()
def ｆｉｒｓｔ():
    print("ran first")


@cli.command()
def match():
    print("ran match")


@cli.command()
def type():  # noqa: A001
    print("ran type")


ｃｌｉ.commands.pop("x")

__all__ = ["cli"]
