import click


@click.command()
def second():
    print("ran second")


@click.group()
@click.pass_context
def cli(ctx):
    if ctx.invoked_subcommand == "x":
        ctx.invoke(second)
        ctx.exit(0)


@cli.command("x")
def first():
    print("ran first")


@cli.command("y")
def third():
    print("ran third")
