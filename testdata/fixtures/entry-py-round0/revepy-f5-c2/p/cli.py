import click


@click.group(chain=True)
def cli():
    pass


@cli.group()
def sub():
    pass


@sub.command()
def leaf():
    print("ran leaf")
