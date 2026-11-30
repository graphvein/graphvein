from fastapi import FastAPI

from star.listed import *

# P17 (FR-2): listed in __all__, a private name included.
star_listed_app = FastAPI()
star_listed_app.include_router(make_listed())
star_listed_app.include_router(_make_listed_private())
