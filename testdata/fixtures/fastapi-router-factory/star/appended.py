from fastapi import APIRouter

__all__ = []
__all__.append("make_appended")


def make_appended():
    router = APIRouter(prefix="/t096/appended")

    @router.get("/x")
    def appended_x():
        return {}

    return router
