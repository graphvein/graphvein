import logging
import logging.handlers

import click

RESERVED = frozenset(logging.makeLogRecord({}).__dict__) | {"message"}


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")
