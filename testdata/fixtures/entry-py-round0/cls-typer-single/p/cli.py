import typer

app = typer.Typer()



@app.command()
def only():
    print("ran only")
