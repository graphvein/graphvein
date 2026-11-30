from fastapi import FastAPI

from star.listed import *

# C13 (FR-2): not in __all__: NameError.
crash_star_unlisted_app = FastAPI()
crash_star_unlisted_app.include_router(make_unlisted())
