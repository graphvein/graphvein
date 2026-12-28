"""An orchestrator whose login checks ask another service."""

import os

import httpx
import requests
from fastapi import Depends, FastAPI, HTTPException, Request

app = FastAPI()
USERS_URL = os.environ["USERS_URL"]
FIXED_URL = "http://admin:secret@users:8000"


def remote_login(request: Request):
    token = request.headers.get("Authorization")
    r = httpx.get(f"{USERS_URL}/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.json()


def remote_fixed(request: Request):
    r = requests.get(FIXED_URL + "/verify?full=1", headers={"Authorization": request.headers.get("Authorization")})
    if not r.ok:
        raise HTTPException(status_code=401)


async def remote_raises(request: Request):
    async with httpx.AsyncClient() as client:
        r = await client.get(f"{USERS_URL}/verify", headers={"Authorization": request.headers.get("Authorization")})
        r.raise_for_status()


def remote_body(request: Request):
    r = httpx.post(f"{USERS_URL}/check", json={"token": request.headers.get("Authorization")})
    if not r.json()["active"]:
        raise HTTPException(status_code=401)


def remote_guarded(request: Request):
    token = request.headers.get("Authorization")
    if not token:
        raise HTTPException(status_code=401)
    r = httpx.get(f"{USERS_URL}/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/remote")
def a(user=Depends(remote_login)):
    return {}


@app.get("/unknown/fixed")
def b(user=Depends(remote_fixed)):
    return {}


@app.get("/unknown/raises")
def c(user=Depends(remote_raises)):
    return {}


@app.get("/unknown/body")
def d(user=Depends(remote_body)):
    return {}


@app.get("/seen/remote-guarded")
def e(user=Depends(remote_guarded)):
    return {}


@app.get("/none/proxy")
def f(request: Request):
    return httpx.get(f"{USERS_URL}/me", headers={"Authorization": request.headers.get("Authorization")}).json()
