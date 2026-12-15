import click


@click.group()
def cli():
    pass


@cli.command("x")
def first():
    print("ran first")



import p.plug  # noqa: E402,F401


class Registrar:
    @cli.command("y")
    def in_class():
        print("ran in_class")


@cli.command("z")
def late_z():
    print("ran late_z")


if __name__ == "__main__":
    @cli.command("m")
    def only_main():
        print("ran only_main")

    cli()
