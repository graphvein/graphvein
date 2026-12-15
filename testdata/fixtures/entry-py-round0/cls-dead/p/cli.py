import sys
from typing import TYPE_CHECKING

import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")



def never():
    @cli.command("n")
    def in_never():
        print("ran in_never")


def returns_early():
    return

    @cli.command("r")
    def after_return():
        print("ran after_return")


returns_early()

if False:
    @cli.command("f")
    def in_false():
        print("ran in_false")

if TYPE_CHECKING:
    @cli.command("t")
    def in_type_checking():
        print("ran in_type_checking")

if sys.version_info < (3, 0):
    @cli.command("v")
    def old_python():
        print("ran old_python")


def s():
    print("ran shadowed")


@cli.command("s")
def s():  # noqa: F811
    print("ran s")
