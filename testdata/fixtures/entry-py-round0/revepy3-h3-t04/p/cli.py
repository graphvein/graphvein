import typer

app = typer.Typer()


@app.callback()
def main():
    print("ran main")



@app.command()
def a():
    print("ran a")


class _Run:
    app()


@app.command()
def late():
    print("ran late")
