import click


@click.group()
def cli():
    pass


@cli.command("a")
def first():
    print("ran first")


if __name__ != "__main__":
    pass
else:
    @cli.command("m")
    def only_main():
        print("ran only_main")

    cli()
