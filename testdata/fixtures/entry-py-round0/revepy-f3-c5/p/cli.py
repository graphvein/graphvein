import click


@click.group()
def cli():
    pass


@cli.command("before")
def before():
    print("ran before")


if __name__ == "__main__":
    cli()


@cli.command("after")
def after():
    print("ran after")
