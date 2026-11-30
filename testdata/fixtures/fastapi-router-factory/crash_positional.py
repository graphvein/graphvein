from fastapi import APIRouter, FastAPI

crash_positional_app = FastAPI()


# APIRouter.__init__ is keyword-only: the call raises TypeError (FR-1).
def positional():
    router = APIRouter("/positional")

    @router.get("/x")
    def positional_x():
        return {}

    return router


crash_positional_app.include_router(positional())
