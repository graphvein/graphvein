from fastapi import FastAPI

from star.namespace import *

# R33 (FR-2, T108 B9): the star-imported module mentions vars().
star_namespace_app = FastAPI()
star_namespace_app.include_router(make_namespace())
