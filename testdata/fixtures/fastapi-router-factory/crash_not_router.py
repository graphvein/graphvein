from fastapi import FastAPI

crash_not_router_app = FastAPI()


def app_factory():
    sub = FastAPI(title="sub")
    return sub


# include_router of a FastAPI app raises.
crash_not_router_app.include_router(app_factory())
