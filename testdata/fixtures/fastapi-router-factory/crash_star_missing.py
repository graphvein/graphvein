from fastapi import FastAPI

from star.missing import *

# C15 (FR-2): __all__ names an unbound name: AttributeError at the import.
crash_star_missing_app = FastAPI()
crash_star_missing_app.include_router(make_missing())
