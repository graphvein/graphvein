import click


@click.group()
def cli():
    pass


@cli.command("a")
def a():
    print("ran a")


@cli.result_callback()
def done(result):
    print("done")


SHORT = cli.get_short_help_str()
SUB_SHORT = a.get_short_help_str(30)
