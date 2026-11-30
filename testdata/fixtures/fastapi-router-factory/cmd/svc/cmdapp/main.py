"""T092 Revision 4 command-line starts (row FS-4): one factory per case.

Each factory builds its own app with one route; a command line in a
committed file of this directory tree starts it (cases K1 to K8) or
fails to (N1 to N14). See the fixture README.
"""

from fastapi import FastAPI


def create_sh():
    app = FastAPI()

    @app.get("/cmd/sh")
    def handler():
        return {}

    return app


def create_compose():
    app = FastAPI()

    @app.get("/cmd/compose")
    def handler():
        return {}

    return app


def create_named():
    app = FastAPI()

    @app.get("/cmd/named")
    def handler():
        return {}

    return app


def create_docker():
    app = FastAPI()

    @app.get("/cmd/docker")
    def handler():
        return {}

    return app


def create_make():
    app = FastAPI()

    @app.get("/cmd/make")
    def handler():
        return {}

    return app


def create_procfile():
    app = FastAPI()

    @app.get("/cmd/procfile")
    def handler():
        return {}

    return app


def create_npm():
    app = FastAPI()

    @app.get("/cmd/npm")
    def handler():
        return {}

    return app


def create_poe():
    app = FastAPI()

    @app.get("/cmd/poe")
    def handler():
        return {}

    return app


def create_gunicorn():
    app = FastAPI()

    @app.get("/cmd/gunicorn")
    def handler():
        return {}

    return app


def neg_nofactory():
    app = FastAPI()

    @app.get("/cmd/neg-nofactory")
    def handler():
        return {}

    return app


def neg_fastapi():
    app = FastAPI()

    @app.get("/cmd/neg-fastapi")
    def handler():
        return {}

    return app


def neg_option():
    app = FastAPI()

    @app.get("/cmd/neg-option")
    def handler():
        return {}

    return app


def neg_config():
    app = FastAPI()

    @app.get("/cmd/neg-config")
    def handler():
        return {}

    return app


def neg_worker():
    app = FastAPI()

    @app.get("/cmd/neg-worker")
    def handler():
        return {}

    return app


def neg_subst():
    app = FastAPI()

    @app.get("/cmd/neg-subst")
    def handler():
        return {}

    return app


def neg_env():
    app = FastAPI()

    @app.get("/cmd/neg-env")
    def handler():
        return {}

    return app


def neg_attr():
    app = FastAPI()

    @app.get("/cmd/neg-attr")
    def handler():
        return {}

    return app


def neg_module():
    app = FastAPI()

    @app.get("/cmd/neg-module")
    def handler():
        return {}

    return app


def neg_needs(settings):
    app = FastAPI()

    @app.get("/cmd/neg-needs")
    def handler():
        return {}

    return app


def neg_position():
    app = FastAPI()

    @app.get("/cmd/neg-position")
    def handler():
        return {}

    return app


def neg_orpos():
    app = FastAPI()

    @app.get("/cmd/neg-orpos")
    def handler():
        return {}

    return app


def neg_entry():
    app = FastAPI()

    @app.get("/cmd/neg-entry")
    def handler():
        return {}

    return app


def neg_abbrev():
    app = FastAPI()

    @app.get("/cmd/neg-abbrev")
    def handler():
        return {}

    return app


async def neg_async():
    app = FastAPI()

    @app.get("/cmd/neg-async")
    def handler():
        return {}

    return app


def neg_ambiguous():
    app = FastAPI()

    @app.get("/cmd/neg-ambiguous")
    def handler():
        return {}

    return app


def neg_lost():
    app = FastAPI()

    @app.get("/cmd/neg-lost")
    def handler():
        return {}

    return app
