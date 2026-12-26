import click


@click.group()
def main():
    pass


@main.command()
def one():
    pass


@click.command()
def two():
    pass


main.add_command(two)
