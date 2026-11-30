from fastapi import APIRouter

# R33 (FR-2, T108 B9): vars() at module level is the module namespace; it
# rebinds make_namespace after its def.


def make_namespace():
    router = APIRouter(prefix="/t108/namespace-own")

    @router.get("/x")
    def namespace_own_x():
        return {}

    return router


def _make_namespace_other():
    router = APIRouter(prefix="/t108/namespace-other")

    @router.get("/x")
    def namespace_other_x():
        return {}

    return router


vars()["make_namespace"] = _make_namespace_other
