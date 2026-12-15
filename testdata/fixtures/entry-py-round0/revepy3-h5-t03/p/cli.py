import sys

import typer

app = typer.Typer()



def other():
    print("ran other")


def check():
    if sys.argv[1:2] == ["x"]:
        other()
        raise typer.Exit()


@app.callback()
def main():
    check()


@app.command("x")
def first():
    print("ran first")


@app.command("y")
def second():
    print("ran second")
