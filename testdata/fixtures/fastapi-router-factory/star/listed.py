from fastapi import APIRouter

__all__ = ["make_listed", "_make_listed_private"]


def make_listed():
    router = APIRouter(prefix="/t096/listed")

    @router.get("/x")
    def listed_x():
        return {}

    return router


def _make_listed_private():
    router = APIRouter(prefix="/t096/listed-private")

    @router.get("/x")
    def listed_private_x():
        return {}

    return router


def make_unlisted():
    router = APIRouter(prefix="/t096/unlisted")

    @router.get("/x")
    def unlisted_x():
        return {}

    return router
