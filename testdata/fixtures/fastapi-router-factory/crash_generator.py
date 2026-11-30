from fastapi import APIRouter, FastAPI

crash_generator_app = FastAPI()


def generator_factory():
    router = APIRouter(prefix="/generator")

    @router.get("/x")
    def generator_x():
        return {}

    yield router
    return router


# include_router of a generator raises.
crash_generator_app.include_router(generator_factory())
