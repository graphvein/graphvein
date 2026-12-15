from enum import Enum
from pathlib import Path

import typer


class Color(str, Enum):
    red = "red"
    blue = "blue"


app = typer.Typer()


@app.command()
def paint(color: Color = Color.red) -> None:
    print("ran paint")


@app.command()
def save(target: Path = "out.txt") -> None:
    print("ran save")


@app.command()
def plain() -> None:
    print("ran plain")


class Color(str, Enum):
    green = "green"


Path = int
