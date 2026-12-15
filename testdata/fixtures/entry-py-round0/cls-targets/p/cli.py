import sys

import click


@click.group()
def cli():
    pass



if sys.version_info >= (3, 14):
    @cli.command("new")
    def new():
        print("ran new")
else:
    @cli.command("old")
    def old():
        print("ran old")

if sys.platform == "win32":
    @cli.command("win")
    def win():
        print("ran win")
else:
    @cli.command("posix")
    def posix():
        print("ran posix")
