import click


@click.group()
def cli():
    pass


@cli.command("o")
def other():
    print("ran other")


if "__main__" != __name__:
    @cli.command("imported")
    def imported():
        print("ran imported")
else:
    cli()
