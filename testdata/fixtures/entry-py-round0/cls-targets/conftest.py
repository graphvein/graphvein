from p.cli import cli


@cli.command("test")
def test_only():
    print("ran test_only")
