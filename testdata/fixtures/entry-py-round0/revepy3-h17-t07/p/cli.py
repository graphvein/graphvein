import typer

app = typer.Typer()


@app.callback()
def main():
    print("ran main")



@app.command()
def first(force: bool = None):
    print("ran first")


@app.command()
def second():
    print("ran second")
