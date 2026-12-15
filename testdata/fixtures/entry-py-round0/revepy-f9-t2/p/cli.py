import typer

app = typer.Typer()
sub_a = typer.Typer()
sub_b = typer.Typer()


@app.callback()
def main():
    print("ran main")



@sub_b.command("x")
def from_b():
    print("ran from_b")


@sub_b.command("y")
def y_b():
    print("ran y_b")


@sub_a.command("x")
def from_a():
    print("ran from_a")


@sub_a.command("z")
def z_a():
    print("ran z_a")


app.add_typer(sub_a)
app.add_typer(sub_b)
