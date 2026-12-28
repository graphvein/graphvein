"""Forms in which a login check is, or only looks like, one."""

import logging

import company_auth
import company_errors
from fastapi import Depends, FastAPI, Header, HTTPException, Request
from fastapi.security import HTTPBearer
from starlette.concurrency import run_in_threadpool
from starlette.exceptions import HTTPException as BaseHTTPException

app = FastAPI()
bearer = HTTPBearer()
logger = logging.getLogger(__name__)


class AuthError(HTTPException):
    def __init__(self):
        super().__init__(status_code=401)


class Broken(Exception):
    pass


def caught_base(request: Request):
    try:
        if not request.headers.get("authorization"):
            raise AuthError()
    except HTTPException:
        return None


def caught_other(request: Request):
    try:
        if not request.headers.get("authorization"):
            raise AuthError()
    except (Broken, KeyError):
        return None


def caught_starlette(request: Request):
    try:
        if not request.headers.get("authorization"):
            raise AuthError()
    except BaseHTTPException:
        return None


def caught_lookup(request: Request):
    try:
        if not request.headers.get("authorization"):
            raise KeyError("authorization")
    except LookupError:
        return None


def by_package(authorization: str | None = Header(None)):
    return company_auth.verify(authorization)


def by_deny(request: Request):
    if not request.headers.get("authorization"):
        company_errors.deny()


def by_print(authorization: str | None = Header(None)):
    print("login", authorization)
    logger.info("login %s", authorization)


def logged(token=Depends(bearer)):
    logger.info(token)
    print(len(str(token.credentials)))


def compared(token=Depends(bearer)):
    if token.credentials != "good":
        raise HTTPException(status_code=401)


def handed(token=Depends(bearer)):
    return company_auth.verify(token.credentials)


def passed_on(token=Depends(bearer)):
    return token


def used_later(token=Depends(passed_on)):
    if token.credentials != "good":
        raise HTTPException(status_code=401)


def need_key(request: Request):
    if not request.headers.get("x-api-key"):
        raise HTTPException(status_code=401)


async def in_thread(request: Request):
    await run_in_threadpool(need_key, request)


def replaced_user(request: Request):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


def guest():
    return {"name": "guest"}


app.dependency_overrides[replaced_user] = guest


@app.get("/none/caught-base")
def route_caught_base(user=Depends(caught_base)):
    return {}


@app.get("/seen/caught-other")
def route_caught_other(user=Depends(caught_other)):
    return {}


@app.get("/none/caught-starlette")
def route_caught_starlette(user=Depends(caught_starlette)):
    return {}


@app.get("/none/caught-lookup")
def route_caught_lookup(user=Depends(caught_lookup)):
    return {}


@app.get("/unknown/package")
def route_package(user=Depends(by_package)):
    return {}


@app.get("/unknown/deny")
def route_deny(user=Depends(by_deny)):
    return {}


@app.get("/none/print")
def route_print(user=Depends(by_print)):
    return {}


@app.get("/unknown/logged")
def route_logged(user=Depends(logged)):
    return {}


@app.get("/seen/compared")
def route_compared(user=Depends(compared)):
    return {}


@app.get("/seen/handed")
def route_handed(user=Depends(handed)):
    return {}


@app.get("/seen/used-later")
def route_used_later(user=Depends(used_later)):
    return {}


@app.get("/seen/thread")
def route_thread(user=Depends(in_thread)):
    return {}


@app.get("/unknown/replaced")
def route_replaced(user=Depends(replaced_user)):
    return {}
