import sys

import click


def other():
    print("ran other")


@click.group()
def cli():
    if "x" in sys.orig_argv:
        other()
        sys.exit(0)


@cli.command("x")
def first():
    print("ran first")


@cli.command("y")
def second():
    print("ran second")
