from fastapi import FastAPI

from star.plain import *

# C14 (FR-2): a private name without __all__: NameError.
crash_star_private_app = FastAPI()
crash_star_private_app.include_router(_make_private())
