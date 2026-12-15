import typer

app = typer.Typer()
COUNT = typer.Option(1, "--n", default_factory=lambda: 2)


@app.callback()
def main():
    print("ran main")



@app.command()
def first(n: int = COUNT):
    print("ran first")



@app.command()
def second():
    print("ran second")
