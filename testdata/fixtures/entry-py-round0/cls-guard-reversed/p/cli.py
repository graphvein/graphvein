import click


@click.group()
def cli():
    pass


@cli.command("a")
def first():
    print("ran first")


if "__main__" == __name__:
    @cli.command("m")
    def only_main():
        print("ran only_main")

    cli()
