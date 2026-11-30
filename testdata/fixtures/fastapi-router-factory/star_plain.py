from fastapi import FastAPI

from star.plain import *

# P16 (FR-2): a star-imported factory, no __all__.
star_plain_app = FastAPI()
star_plain_app.include_router(make_star())


def install():
    # R29 (FR-2): a call in a function body (it may run before the import).
    star_plain_app.include_router(make_star(), prefix="/t096/in-function")


install()
