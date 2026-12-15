from typing import Optional

import typer

app = typer.Typer()


@app.command()
def hello(name: str | None = typer.Option(None, "--name", help="Who.")) -> None:
    print("ran hello")


@app.command()
def bye(count: Optional[int] = None, tag: None | str = typer.Option(None, "--tag")) -> None:
    print("ran bye")
