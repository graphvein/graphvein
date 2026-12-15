import typer

app = typer.Typer(suggest_commands=False)


@app.callback(name="root")
def main():
    print("ran main")


@app.command()
def a():
    print("ran a")
