import os
import sys

import click

sys.argv = ["prog", "run"]
sys.argv[1:] = ["serve"]
sys.argv.append("--verbose")
os.environ["MODE"] = "test"
mode = os.environ.get("MODE", "dev")


@click.command()
def run():
    pass


if mode == "dev":
    run(["--help"])
run.main(args=["x"], standalone_mode=False)
