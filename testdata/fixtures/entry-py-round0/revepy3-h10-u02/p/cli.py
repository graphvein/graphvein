import os

import typer

app = typer.Typer()
sub = typer.Typer()


@app.callback()
def main():
    print("ran main")



@app.command("y")
def ycmd():
    print("ran ycmd")


@sub.command()
def leaf():
    print("ran leaf")


@sub.command()
def leaf2():
    print("ran leaf2")


if os.environ.get("Y"):
    app.add_typer(sub, name="y")
