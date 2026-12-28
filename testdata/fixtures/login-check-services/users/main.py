import os

import httpx
from fastapi import Depends, FastAPI, HTTPException, Request
from fastapi.responses import RedirectResponse

app = FastAPI()
AUTH_URL = os.environ["AUTH_URL"]
GATEWAY_URL = os.environ["GATEWAY_URL"]
TOKENS = {"t1": "ada"}


@app.get("/seen/verify")
def verify(request: Request):
    token = request.headers.get("Authorization")
    if token is None or token not in TOKENS:
        raise HTTPException(status_code=401)
    return {"user": TOKENS[token]}


@app.get("/seen/session")
def session(request: Request):
    sid = request.cookies.get("session")
    if sid is None or sid not in TOKENS:
        raise HTTPException(status_code=403)
    return {"user": TOKENS[sid]}


@app.get("/seen/any-value")
def any_value(request: Request):
    """Refuses a request without the header and tests no value."""
    if request.headers.get("Authorization") is None:
        raise HTTPException(status_code=401)
    return {"ok": True}


@app.get("/seen/page")
def page(request: Request):
    if request.cookies.get("session") is None:
        return RedirectResponse("/login")
    return {}


@app.get("/none/profile")
def profile():
    return {}


@app.get("/none/avatar")
def avatar():
    """Only a route with a login check calls it."""
    return {}


@app.get("/unknown/status")
def status(request: Request):
    return check_elsewhere(request)


def trusted(request: Request):
    return registry.lookup(request)


@app.get("/unknown/marked")
def marked(user=Depends(trusted)):
    return {}


@app.get("/seen/chain")
def chain(request: Request):
    r = httpx.get(f"{AUTH_URL}/seen/token", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.json()


@app.get("/unknown/loop-back")
def loop_back(request: Request):
    r = httpx.get(f"{GATEWAY_URL}/unknown/loop", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.json()
