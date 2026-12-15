from typing import Annotated

import typer

app = typer.Typer()


@app.command()
def deploy(force: bool = typer.Option(False, "--force/--no-force", help="Overwrite."), dry: Annotated[bool, typer.Option("--dry/--wet")] = True) -> None:
    print("ran deploy")


@app.command()
def status() -> None:
    print("ran status")
