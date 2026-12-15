import typer

app = typer.Typer()
sub = typer.Typer()


@app.callback()
def main():
    print("ran main")



@sub.callback()
def sub_callback():
    print("ran sub_callback")


@sub.command()
def leaf():
    print("ran leaf")


@sub.command()
def other():
    print("ran other")


app.add_typer(sub, name="s", callback=None)
