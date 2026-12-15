import typer

app = typer.Typer()
sub = typer.Typer(name="users")


@app.callback()
def main():
    print("ran main")



@sub.command()
def create():
    print("ran create")


app.add_typer(sub, name=None)
