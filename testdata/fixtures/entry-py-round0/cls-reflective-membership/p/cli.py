import sys

import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")


if "p.extra" in sys.modules:
    @cli.command("x")
    def x():
        print("ran x")

if "p.extra" not in sys.modules:
    @cli.command("b")
    def b():
        print("ran b")
