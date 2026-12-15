import typer

app = typer.Typer()


@app.command()
def tag(name: str = typer.Option("x", "--name/--no-name")) -> None:
    print("ran tag")


@app.command()
def other() -> None:
    print("ran other")
