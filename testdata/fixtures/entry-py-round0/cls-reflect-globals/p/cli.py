import typer

import p.settings  # noqa: F401

app = typer.Typer()


@app.command()
def hello() -> None:
    print("ran hello")


@app.command()
def bye() -> None:
    print("ran bye")


@app.command()
def stay() -> None:
    print("ran stay")
