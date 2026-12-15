from typing import Annotated

import typer

app = typer.Typer()


@app.command()
def hello(count: Annotated[int, typer.Option(3, "--count")] = 1) -> None:
    print("ran hello")


@app.command()
def bye(force: Annotated[bool, typer.Option("--force")] = typer.Option(False)) -> None:
    print("ran bye")
