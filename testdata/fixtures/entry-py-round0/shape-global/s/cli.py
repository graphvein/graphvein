import typer

app = typer.Typer()


@app.command()
def keep(name: str = "x") -> None:
    print("ran keep")


@app.command()
def level(n: int = 1) -> None:
    print("ran level")


def configure() -> None:
    global int
    int = str


other = 1
