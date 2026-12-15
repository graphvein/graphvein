from __future__ import annotations

from typing import TYPE_CHECKING

import typer

app = typer.Typer()

if TYPE_CHECKING:
    from pathlib import Path


@app.callback()
def main():
    print("ran main")



@app.command()
def first(p: Path):
    print("ran first")


@app.command()
def second():
    print("ran second")
