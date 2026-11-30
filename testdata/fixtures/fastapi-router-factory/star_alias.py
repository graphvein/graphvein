from fastapi import FastAPI

import star.other as other
from star.plain import *

# R34 (FR-2, T108 B9): globals through an alias rebinds the name too.
namespace = globals
namespace()["make_star"] = other.make_other
star_alias_app = FastAPI()
star_alias_app.include_router(make_star(), prefix="/t108/alias")
