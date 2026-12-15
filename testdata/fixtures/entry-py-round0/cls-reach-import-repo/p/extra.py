from p.cli import cli


@cli.command("x")
def x():
    print("ran x")
