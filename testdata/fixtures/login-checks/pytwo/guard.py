import os

from fastapi import FastAPI, Request
from starlette.responses import JSONResponse


async def need_login(request: Request, call_next):
    if not request.headers.get("authorization"):
        return JSONResponse({}, status_code=401)
    return await call_next(request)


def guard(app: FastAPI):
    app.middleware("http")(need_login)


def on_condition(app: FastAPI):
    if os.getenv("CLOSED"):
        app.middleware("http")(need_login)
