from flask import Flask
from flask.cli import AppGroup

app = Flask(__name__)
jobs = AppGroup("jobs")


@app.cli.command("seed")
def seed():
    pass


@jobs.command()
def purge():
    pass


def register(app: Flask, other):
    @app.cli.command()
    def later():
        pass

    @other.cli.command()
    def not_counted():
        pass
