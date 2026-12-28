"""Helpers that give their refusal back to the route."""

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

app = FastAPI()


def token_of(request: Request):
    return request.headers.get("authorization")


def refusal(request: Request):
    if not token_of(request):
        return JSONResponse({"error": "login"}, status_code=401)
    return None


def pair(request: Request):
    token = token_of(request)
    if not token:
        return None, JSONResponse({"error": "login"}, status_code=401)
    return token, None


def check(request: Request):
    token = token_of(request)
    if not token:
        return {"ok": False}
    return {"ok": True, "user": token}


def nothing(request: Request):
    if token_of(request):
        return False


def allow(state: dict):
    state["ok"] = True


@app.get("/seen/pyreturn/response")
def response(request: Request):
    error = refusal(request)
    if error:
        return error
    return {}


@app.get("/seen/pyreturn/tuple")
def two(request: Request):
    user, error = pair(request)
    if error is not None:
        return error
    return {"user": user}


@app.get("/seen/pyreturn/flag")
def flag(request: Request):
    result = check(request)
    if not result["ok"]:
        return JSONResponse({"error": "login"}, status_code=403)
    return result


@app.get("/none/pyreturn/nothing")
def is_false(request: Request):
    # Without a login the helper gives None, which is not False.
    if nothing(request) is False:
        return JSONResponse({"error": "login"}, status_code=401)
    return {}


@app.get("/none/pyreturn/empty")
def empty(request: Request):
    # A header that is not there is None and not an empty text.
    if token_of(request) == "":
        return JSONResponse({"error": "login"}, status_code=401)
    return {}


@app.get("/unknown/pyreturn/changed")
def changed(request: Request):
    state = {"ok": bool(token_of(request))}
    allow(state)
    if not state["ok"]:
        return JSONResponse({"error": "login"}, status_code=401)
    return {}
