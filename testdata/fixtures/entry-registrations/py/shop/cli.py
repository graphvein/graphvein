import click
from click_default_group import DefaultGroup


@click.group(cls=DefaultGroup, default="show", default_if_no_args=True)
def cli():
    """Shop."""


@cli.command()
def show():
    pass


@cli.command("list")
def list_():
    pass


@cli.group()
def orders():
    pass


@orders.command()
def add():
    pass
