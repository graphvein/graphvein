import pathlib
from pathlib import Path
from typing import Annotated, Optional

import typer

app = typer.Typer()


@app.command()
def build(
    src: Path = typer.Option(".", "--src", help="Source directory."),
    out: pathlib.Path = "dist",
) -> None:
    print("ran build")


@app.command()
def check(target: Annotated[Path, typer.Argument(help="File to check.")] = "README", cfg: Optional[Path] = None) -> None:
    print("ran check")
