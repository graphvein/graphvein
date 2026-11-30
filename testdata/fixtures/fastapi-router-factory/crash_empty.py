from fastapi import APIRouter, FastAPI

crash_empty_app = FastAPI()


def empty_factory(prefix=""):
    router = APIRouter(prefix=prefix)

    @router.get("")
    def empty_root():
        return {}

    return router


# include_router without a prefix raises: prefix and path both empty.
crash_empty_app.include_router(empty_factory())
