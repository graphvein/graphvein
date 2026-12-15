import typer

app = typer.Typer()



@app.command()
def first():
    print("ran first")


@app.command()
def second():
    print("ran second")


import p.plug  # noqa: E402,F401
