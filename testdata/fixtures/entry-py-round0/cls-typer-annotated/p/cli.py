from typing import Annotated

import typer

app = typer.Typer()


def _version_callback(value: bool) -> None:
    if value:
        typer.echo("p 0.1.0")
        raise typer.Exit(0)


@app.callback()
def main(
    version: bool = typer.Option(False, "--version", "-V", help="Show the version.", is_eager=True, callback=_version_callback),
) -> None:
    """The p tool."""


@app.command()
def hello(
    name: Annotated[str, typer.Argument(help="Who.")] = "world",
    count: Annotated[int, typer.Option("--count", "-c", help="How often.")] = 1,
    loud: Annotated[bool, typer.Option(help="Shout.")] = False,
) -> None:
    print("ran hello")


@app.command()
def bye(force: Annotated[bool, typer.Option("--force", hidden=True, is_eager=True)] = False) -> None:
    print("ran bye")
