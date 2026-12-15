import os

import click


@click.group(invoke_without_command=bool(os.environ.get("RUN")))
def cli():
    print("ran cli")


@cli.command("x", hidden=bool(os.environ.get("HIDE")))
def first():
    print("ran first")
