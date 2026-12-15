import typer

app = typer.Typer()


def opt():
    return typer.Option(1, "--n", default_factory=lambda: 2)


@app.callback()
def main():
    print("ran main")



@app.command()
def first(n: int = opt()):
    print("ran first")



@app.command()
def second():
    print("ran second")
