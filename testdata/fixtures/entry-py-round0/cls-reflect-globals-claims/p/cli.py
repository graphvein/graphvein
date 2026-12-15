import typer

app = typer.Typer()


@app.command()
def hello() -> None:
    print("ran hello")


@app.command()
def bye() -> None:
    print("ran bye")


globals()["app"] = typer.Typer()


@app.command()
def only() -> None:
    print("ran only")
