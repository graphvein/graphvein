import os

import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")



if os.environ.get("EXTRA"):
    @cli.command("extra")
    def extra():
        print("ran extra")


if __name__ == "__main__":
    cli(standalone_mode=False)
    print("ran after_main")
