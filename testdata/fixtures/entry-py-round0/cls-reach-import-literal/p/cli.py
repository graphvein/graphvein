import contextlib
import importlib

import click

with contextlib.suppress(ImportError):
    DECODER = importlib.import_module("json").JSONDecoder


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")
