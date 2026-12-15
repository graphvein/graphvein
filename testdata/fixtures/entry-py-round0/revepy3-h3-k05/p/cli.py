import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")


class _Run:
    cli()


@cli.command("late")
def late():
    print("ran late")
