from fastapi import FastAPI

from star.appended import *

# R31 (FR-2): __all__ built by an append: not read.
star_appended_app = FastAPI()
star_appended_app.include_router(make_appended())
