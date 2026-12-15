from typing import Literal

import typer

app = typer.Typer()


@app.command()
def serve(mode: Literal["dev", "prod"] = "dev", log: Literal["quiet"] = typer.Option("quiet", "--log")) -> None:
    print("ran serve")


@app.command()
def stop() -> None:
    print("ran stop")
