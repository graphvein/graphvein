from fastapi import APIRouter, FastAPI


def make_deleted():
    # C12 (FR-3): `del` before the call: UnboundLocalError.
    p = "/t096/deleted"
    del p
    router = APIRouter(prefix=p)

    @router.get("/x")
    def deleted_x():
        return {}

    return router


crash_local_del_app = FastAPI()
crash_local_del_app.include_router(make_deleted())
