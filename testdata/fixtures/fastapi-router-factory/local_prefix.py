from fastapi import APIRouter, FastAPI

# T096 (row FR-3): a local literal prefix inside a router factory.

GLOBAL_PREFIX = "/t096/global-before"


def make_local():
    # P14: bound once by a direct statement of the body, before the call.
    p = "/t096/local"
    router = APIRouter(prefix=p)

    @router.get("/x")
    def local_x():
        return {}

    return router


def make_annotated():
    # P15: an annotated assignment is the same binding.
    p: str = "/t096/annotated"
    router = APIRouter(prefix=p)

    @router.get("/x")
    def annotated_x():
        return {}

    return router


def make_in_if(flag=True):
    # R24: bound in an `if` block (it may be skipped): not read.
    if flag:
        p = "/t096/in-if"
    router = APIRouter(prefix=p)

    @router.get("/x")
    def in_if_x():
        return {}

    return router


def make_twice():
    # R25: bound twice: not read (FastAPI serves the last value).
    p = "/t096/first"
    p = "/t096/twice"
    router = APIRouter(prefix=p)

    @router.get("/x")
    def twice_x():
        return {}

    return router


def make_global():
    # R26: a `global` declaration: the module name, not read.
    global GLOBAL_PREFIX
    GLOBAL_PREFIX = "/t096/global"
    router = APIRouter(prefix=GLOBAL_PREFIX)

    @router.get("/x")
    def global_x():
        return {}

    return router


def make_nonlocal():
    # R27: a nested function rebinds it through `nonlocal` before the call.
    p = "/t096/nonlocal-before"

    def rebind():
        nonlocal p
        p = "/t096/nonlocal"

    rebind()
    router = APIRouter(prefix=p)

    @router.get("/x")
    def nonlocal_x():
        return {}

    return router


def make_in_with():
    # R28: bound in a `with` block: not a direct statement of the body.
    with open(__file__):
        p = "/t096/in-with"
    router = APIRouter(prefix=p)

    @router.get("/x")
    def in_with_x():
        return {}

    return router


local_app = FastAPI()
local_app.include_router(make_local())
local_app.include_router(make_annotated())
local_app.include_router(make_in_if())
local_app.include_router(make_twice())
local_app.include_router(make_global())
local_app.include_router(make_nonlocal())
local_app.include_router(make_in_with())
