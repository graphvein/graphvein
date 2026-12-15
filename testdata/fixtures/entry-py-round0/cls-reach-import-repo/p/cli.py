import importlib

import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")


importlib.import_module("p.extra")
