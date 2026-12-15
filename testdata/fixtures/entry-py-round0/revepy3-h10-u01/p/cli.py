from p.sub import make

import typer

app = typer.Typer()


@app.callback()
def main():
    print("ran main")



@app.command("x")
def first():
    print("ran first")


app.add_typer(make())
