import click


@click.group()
def cli():
    pass


@cli.command("a")
def first():
    print("ran first")


if __spec__ is not None and __spec__.name == "p.cli":
    @cli.command("m")
    def only_main():
        print("ran only_main")

    cli()
