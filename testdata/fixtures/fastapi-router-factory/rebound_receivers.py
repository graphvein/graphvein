import os

from fastapi import APIRouter, FastAPI

# T125 FXD: a registration binds the object its receiver names when it
# runs. A name rebound after the registration (or conditionally, or read
# from a nested function) does not carry the registration to the later
# object.

# B1: a router rebound after its first registration; only the second
# router is included.
fx_router = APIRouter()


@fx_router.get("/a")
def b1_a():
    return {}


fx_router = APIRouter(prefix="/v2")


@fx_router.get("/b")
def b1_b():
    return {}


# B2: an app rebound between two includes of one router.
fx_sub = APIRouter()


@fx_sub.get("/x")
def b2_x():
    return {}


fx_app = FastAPI()
fx_app.include_router(fx_sub, prefix="/fx-first")
fx_app = FastAPI()
fx_app.include_router(fx_sub, prefix="/fx-second")
fx_app.include_router(fx_router, prefix="/fx-router")


# B3: a helper registers on its parameter, then rebinds it.
def fx_setup(router: APIRouter):
    @router.get("/early")
    def b3_early():
        return {}

    router = FastAPI()


fx_helper = APIRouter()
fx_setup(fx_helper)
fx_app.include_router(fx_helper, prefix="/fx-helper")

# B4: a nested function registers on a module name rebound after the
# function ran; the later object is mounted.
fx_api = FastAPI()


def fx_register():
    @fx_api.get("/fx-inner")
    def b4_inner():
        return {}


fx_register()
fx_api = FastAPI()
fx_app.mount("/fx-m", fx_api)

# B5: a conditional rebinding after the registration.
fx_cond = APIRouter()


@fx_cond.get("/c")
def b5_c():
    return {}


if os.environ.get("GRAPHVEIN_FXD_NEVER_SET"):
    fx_cond = APIRouter()
fx_app.include_router(fx_cond, prefix="/fx-cond")

# B6: an alias taken before the rebinding names the first router.
fx_first = APIRouter()
fx_alias = fx_first
fx_first = APIRouter(prefix="/v2")


@fx_alias.get("/z")
def b6_z():
    return {}


fx_app.include_router(fx_first, prefix="/fx-alias")

# P1: registrations after the last, unconditional binding are read.
fx_after = FastAPI()
fx_after = FastAPI()


@fx_after.get("/fx-after")
def p1_after():
    return {}
