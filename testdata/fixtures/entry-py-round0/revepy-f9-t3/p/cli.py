import typer

app = typer.Typer()
sub = typer.Typer()
grp = typer.Typer()


@app.callback()
def main():
    print("ran main")



@grp.command()
def leaf():
    print("ran leaf")


@grp.command()
def leaf2():
    print("ran leaf2")


sub.add_typer(grp, name="x")


@sub.command("x")
def command_x():
    print("ran command_x")


@sub.command("other")
def other():
    print("ran other")


app.add_typer(sub)
