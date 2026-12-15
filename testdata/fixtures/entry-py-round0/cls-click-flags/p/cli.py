import click


@click.group()
def cli():
    pass


@cli.command("say")
@click.option("--shout/--no-shout", default=False, help="Loud or not.")
@click.option("--color/--no-color", is_flag=True, default=True)
def say(shout, color):
    print("ran say")


@cli.command("quiet")
@click.option("-v/-q", "--verbose/--quiet")
def quiet(verbose):
    print("ran quiet")
