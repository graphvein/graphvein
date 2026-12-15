import click


@click.group()
def cli():
    pass


@cli.command("x")
def first():
    print("ran first")


@cli.command("y")
def second():
    print("ran second")


import p.k01_plug  # noqa: E402,F401

if __name__ == "__main__":
    cli()
