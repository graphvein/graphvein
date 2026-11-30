import fastapi
from fastapi import APIRouter, FastAPI

import shared_router
from shared_router import router as imported_router

review_app = FastAPI()


# Positive: the constructor through a namespace import (FR-1).
def namespace_ctor(prefix="/namespace"):
    router = fastapi.APIRouter(prefix=prefix)

    @router.get("/x")
    def namespace_x():
        return {}

    return router


review_app.include_router(namespace_ctor())


# Positive: a module-level alias of a factory (FR-2).
def aliased(prefix="/aliased"):
    router = APIRouter(prefix=prefix)

    @router.get("/x")
    def aliased_x():
        return {}

    return router


alias = aliased
review_app.include_router(alias(prefix="/alias"))


# Positive: an own raise inside an `if` folded false (FR-1).
def raises_when_off(enabled=True):
    router = APIRouter(prefix="/raise-guarded")
    if not enabled:
        raise RuntimeError("off")

    @router.get("/x")
    def raise_guarded_x():
        return {}

    return router


review_app.include_router(raises_when_off())


# Refused (FR-1): `router` bound to an attribute, an imported router, a
# module-level router, another factory's result, a call of a function that
# returns a router, a conditional expression, a subclass.
def via_attribute():
    router = shared_router.router

    @router.get("/attribute")
    def via_attribute_x():
        return {}

    return router


review_app.include_router(via_attribute())
review_app.include_router(via_attribute(), prefix="/again")


def via_import():
    router = imported_router

    @router.post("/imported")
    def via_import_x():
        return {}

    return router


review_app.include_router(via_import())


def get_shared():
    return imported_router


def via_call():
    router = get_shared()

    @router.put("/called")
    def via_call_x():
        return {}

    return router


review_app.include_router(via_call())


MODULE_ROUTER = APIRouter(prefix="/module-router")


def via_module_router():
    router = MODULE_ROUTER

    @router.get("/x")
    def via_module_router_x():
        return {}

    return router


review_app.include_router(via_module_router())
review_app.include_router(via_module_router(), prefix="/twice")


def inner(prefix="/inner"):
    router = APIRouter(prefix=prefix)

    @router.get("/x")
    def inner_x():
        return {}

    return router


def outer():
    router = inner(prefix="/outer-inner")

    @router.get("/y")
    def outer_y():
        return {}

    return router


review_app.include_router(outer(), prefix="/outer")


def via_conditional_expression(flag=True):
    router = APIRouter(prefix="/ifexp-true") if flag else APIRouter(prefix="/ifexp-false")

    @router.get("/x")
    def ifexp_x():
        return {}

    return router


review_app.include_router(via_conditional_expression())


class PrefixedRouter(APIRouter):
    def __init__(self, *, prefix="", **kwargs):
        super().__init__(prefix="/sub" + prefix, **kwargs)


def subclassed(prefix="/subclassed"):
    router = PrefixedRouter(prefix=prefix)

    @router.get("/x")
    def subclassed_x():
        return {}

    return router


review_app.include_router(subclassed())


# FR-4: a registration in a loop, a match arm or a try part is unknown
# (conditional), whether the statement runs or not.
def empty_loop():
    router = APIRouter(prefix="/empty-loop")
    for _ in []:

        @router.get("/x")
        def empty_loop_x():
            return {}

    return router


review_app.include_router(empty_loop())


def while_false():
    router = APIRouter(prefix="/while-false")
    while False:

        @router.get("/x")
        def while_false_x():
            return {}

    return router


review_app.include_router(while_false())


def loop_once():
    router = APIRouter(prefix="/loop-once")
    for _ in [1]:

        @router.get("/x")
        def loop_once_x():
            return {}

    return router


review_app.include_router(loop_once())


def try_body():
    router = APIRouter(prefix="/try-body")
    try:
        import does_not_exist_t092  # noqa: F401

        @router.get("/x")
        def try_body_x():
            return {}

    except ImportError:

        @router.get("/except")
        def try_except_x():
            return {}

    return router


review_app.include_router(try_body())


def match_arm(mode="b"):
    router = APIRouter(prefix="/match")
    match mode:
        case "a":

            @router.get("/a")
            def match_a():
                return {}

        case _:

            @router.get("/other")
            def match_other():
                return {}

    return router


review_app.include_router(match_arm())


def false_in_loop(flag=False):
    router = APIRouter(prefix="/false-in-loop")
    for _ in [1]:
        if flag:

            @router.get("/x")
            def false_in_loop_x():
                return {}

    @router.get("/y")
    def false_in_loop_y():
        return {}

    return router


review_app.include_router(false_in_loop())


# Positive: an own assert under an `if` folded false (FR-1, Revision 1).
def asserts_when_checked(check=False, prefix="/assert-guarded"):
    if check:
        assert prefix.startswith("/")
    router = APIRouter(prefix=prefix)

    @router.get("/x")
    def assert_guarded_x():
        return {}

    return router


review_app.include_router(asserts_when_checked())
