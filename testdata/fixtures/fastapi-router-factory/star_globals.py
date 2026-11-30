from fastapi import FastAPI

import star.other as other
from star.plain import *

# R32 (FR-2, T108 B9): globals() rebinds the star-imported name.
globals()["make_star"] = other.make_other
star_globals_app = FastAPI()
star_globals_app.include_router(make_star(), prefix="/t108/globals")
