from fastapi import FastAPI

from star.listed import *
from star.plain import *

# R30 (FR-2): two star imports.
star_refused_app = FastAPI()
star_refused_app.include_router(make_star(), prefix="/t096/two-stars")
