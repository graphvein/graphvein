from fastapi import APIRouter


def make_other():
    router = APIRouter(prefix="/t108/other")

    @router.get("/x")
    def other_x():
        return {}

    return router
