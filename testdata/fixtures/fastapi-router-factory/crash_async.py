from fastapi import APIRouter, FastAPI

crash_async_app = FastAPI()


async def async_factory():
    router = APIRouter(prefix="/async")

    @router.get("/x")
    def async_x():
        return {}

    return router


# include_router of a coroutine raises.
crash_async_app.include_router(async_factory())
