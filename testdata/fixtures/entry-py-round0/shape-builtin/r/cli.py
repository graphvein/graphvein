from enum import Enum

import typer


class Mode(str, Enum):
    fast = "fast"


app = typer.Typer()


@app.command()
def count(n: int = 1) -> None:
    print("ran count")


@app.command()
def plain() -> None:
    print("ran plain")


int = Mode
