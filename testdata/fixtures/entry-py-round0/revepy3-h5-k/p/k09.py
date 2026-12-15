import click


def other():
    print("ran other")


def check():
    ctx = click.get_current_context()
    if ctx.invoked_subcommand == "x":
        other()
        ctx.exit(0)


@click.group()
def cli():
    check()


@cli.command("x")
def first():
    print("ran first")


@cli.command("y")
def second():
    print("ran second")
