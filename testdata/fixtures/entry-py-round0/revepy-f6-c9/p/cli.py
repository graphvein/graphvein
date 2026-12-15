import click


@click.group()
def cli():
    pass



@cli.command("a", name="b")
def handler():
    print("ran handler")
