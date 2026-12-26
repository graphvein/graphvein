import os

from fastapi import FastAPI
from starlette.staticfiles import StaticFiles


def mount_page(app: FastAPI):
    app.mount("/", StaticFiles(directory="static"), name="page")


def register(app: FastAPI):
    @app.get("/registered")
    def registered():
        return {}


def nested(app: FastAPI):
    mount_page(app)


def both(app: FastAPI):
    mount_page(app)

    @app.get("/both")
    def both_route():
        return {}


def mount_if_there(app: FastAPI):
    if not os.path.isdir("dist"):
        return
    app.mount("/", StaticFiles(directory="dist"), name="page")

    @app.get("/in-exit")
    def in_exit():
        return {}
