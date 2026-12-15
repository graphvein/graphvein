import click


@click.group()
def cli():
    pass


@cli.command("x")
def always():
    print("ran always")


try:
    import p_optional_dependency_missing  # noqa: F401

    @cli.command("x")
    def optional():
        print("ran optional")
except ImportError:
    pass
