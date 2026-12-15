import click


@click.group()
def cli():
    pass


@cli.command("before")
def before():
    print("ran before")


cli.main(standalone_mode=False)


@cli.command("after")
def after():
    print("ran after")
