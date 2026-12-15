import click


@click.group()
def cli():
    pass



@cli.command()
def hello_command():
    print("ran hello_command")
