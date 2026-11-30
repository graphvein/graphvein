from fastapi import APIRouter, FastAPI

# Factories a launcher starts through uvicorn (T092 Revision 3, row FS-2).
launched = APIRouter(prefix="/launched")


@launched.get("/x")
def launched_x():
    return {}


# S6 (FS-2): started by `uvicorn.run("starts_pkg.factory:create_app",
# factory=True)`.
def create_app():
    app = FastAPI()
    app.include_router(launched, prefix="/s6")
    return app


# S7 (FS-3): started by `uvicorn.run(make_s7(), ...)`.
def make_s7():
    app = FastAPI()
    app.include_router(launched, prefix="/s7")
    return app


# S8: no `factory=True`: uvicorn still calls it (its factory detection),
# Graphvein does not read that: served, conditional.
def no_flag_app():
    app = FastAPI()
    app.include_router(launched, prefix="/s8-no-flag")
    return app


# S9: needs an argument: uvicorn exits, nothing served; conditional.
def needs_argument(settings):
    app = FastAPI()
    app.include_router(launched, prefix="/s9-needs-argument")
    return app


# S10: a generator: uvicorn's call runs no body; conditional.
def generator_app():
    app = FastAPI()
    app.include_router(launched, prefix="/s10-generator")
    yield app
