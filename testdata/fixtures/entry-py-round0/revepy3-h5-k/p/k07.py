import sys

import click


def other():
    print("ran other")


def check():
    if sys.argv[1:2] == ["x"]:
        other()
        sys.exit(0)


@click.group()
def cli():
    check()


@cli.command("x")
def first():
    print("ran first")


@cli.command("y")
def second():
    print("ran second")
