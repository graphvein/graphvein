import typer


def make():
    s = typer.Typer()
    inner = typer.Typer()

    @inner.command()
    def leaf():
        print("ran leaf")

    @inner.command()
    def leaf2():
        print("ran leaf2")

    s.add_typer(inner, name="x")
    return s
