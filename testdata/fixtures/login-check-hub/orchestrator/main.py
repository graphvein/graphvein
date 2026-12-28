import os

import httpx
from fastapi import Depends, FastAPI, HTTPException, Request

app = FastAPI()
USERS_URL = os.environ["USERS_URL"]
ORDERS_URL = os.environ["ORDERS_URL"]
KEYS = {"k1": "ada"}


def local_login(request: Request):
    key = request.headers.get("x-api-key")
    if key is None or key not in KEYS:
        raise HTTPException(status_code=401)
    return KEYS[key]


def remote_login(request: Request):
    token = request.headers.get("Authorization")
    r = httpx.get(f"{USERS_URL}/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.json()


def remote_login_guarded(request: Request):
    token = request.headers.get("Authorization")
    if not token:
        raise HTTPException(status_code=401)
    r = httpx.get(f"{USERS_URL}/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.json()


@app.get("/a-local")
def a_local(user=Depends(local_login)):
    return httpx.get(f"{ORDERS_URL}/orders").json()


@app.get("/b-remote")
def b_remote(user=Depends(remote_login)):
    return httpx.get(f"{ORDERS_URL}/orders").json()


@app.get("/c-remote-guarded")
def c_remote_guarded(user=Depends(remote_login_guarded)):
    return httpx.get(f"{ORDERS_URL}/orders").json()


@app.get("/d-open")
def d_open():
    return httpx.get(f"{ORDERS_URL}/orders").json()
