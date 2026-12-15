import enum
from enum import Enum, StrEnum
from typing import Annotated

import typer


class Format(str, Enum):
    json = "json"
    text = "text"


class Level(StrEnum):
    low = "low"
    high = "high"


class Shade(enum.Enum):
    dark = "dark"
    light = "light"


app = typer.Typer()


@app.command()
def export(fmt: Format = Format.json, level: Level = typer.Option(Level.low, "--level")) -> None:
    print("ran export")


@app.command()
def paint(shade: Annotated[Shade, typer.Option("--shade")] = Shade.dark, fallback: Format = "text") -> None:
    print("ran paint")
