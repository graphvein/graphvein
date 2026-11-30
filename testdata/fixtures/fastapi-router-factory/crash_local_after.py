from fastapi import APIRouter, FastAPI


def make_after():
    # C11 (FR-3): the local is bound after the call: UnboundLocalError.
    router = APIRouter(prefix=p)
    p = "/t096/after"

    @router.get("/x")
    def after_x():
        return {}

    return router


crash_local_after_app = FastAPI()
crash_local_after_app.include_router(make_after())
