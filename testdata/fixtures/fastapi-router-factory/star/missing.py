from fastapi import APIRouter

# __all__ names a name the module does not bind: the star import raises.
__all__ = ["make_missing", "not_defined"]


def make_missing():
    router = APIRouter(prefix="/t096/missing")

    @router.get("/x")
    def missing_x():
        return {}

    return router
