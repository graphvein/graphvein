from fastapi import APIRouter

# No __all__: a star import binds every public name.


def make_star():
    router = APIRouter(prefix="/t096/star")

    @router.get("/x")
    def star_x():
        return {}

    return router


def _make_private():
    router = APIRouter(prefix="/t096/private")

    @router.get("/x")
    def private_x():
        return {}

    return router
