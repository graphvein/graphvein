"""One route per form of a login check that asks another service."""

import functools
import os

import aiohttp
import httpx
import requests
from fastapi import Depends, FastAPI, HTTPException, Request, Response
from fastapi.security import OAuth2PasswordBearer

app = FastAPI()
USERS_URL = os.environ["USERS_URL"]
AUTH_URL = os.environ["AUTH_URL"]
ORDERS_URL = os.environ["ORDERS_URL"]
STOCK_URL = os.environ["STOCK_URL"]
UNSET_URL = os.environ["UNSET_URL"]
SERVICE_KEY = os.environ["SERVICE_KEY"]
SHARED = httpx.Client()
CACHE = {}
scheme = OAuth2PasswordBearer(tokenUrl="token")


@functools.lru_cache
def user_of(token):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.text


@settings.cached
def cached_user(token):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.text


def ask_seen_status(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return r.json()


@app.get("/seen/status")
def seen_status(user=Depends(ask_seen_status)):
    return {}


def ask_seen_at_least_400(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code >= 400:
        raise HTTPException(status_code=401)


@app.get("/seen/at-least-400")
def seen_at_least_400(user=Depends(ask_seen_at_least_400)):
    return {}


def ask_seen_listed_status(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code in (401, 403):
        raise HTTPException(status_code=401)
    r.raise_for_status()


@app.get("/seen/listed-status")
def seen_listed_status(user=Depends(ask_seen_listed_status)):
    return {}


def ask_seen_is_success(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if not r.is_success:
        raise HTTPException(status_code=401)


@app.get("/seen/is-success")
def seen_is_success(user=Depends(ask_seen_is_success)):
    return {}


def ask_seen_raised(request: Request):
    try:
        r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")}, timeout=5)
        r.raise_for_status()
    except httpx.HTTPStatusError:
        raise HTTPException(status_code=401)
    except httpx.RequestError:
        raise HTTPException(status_code=503)


@app.get("/seen/raised")
def seen_raised(user=Depends(ask_seen_raised)):
    return {}


def ask_seen_timeout(request: Request):
    try:
        r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    except httpx.TimeoutException:
        raise HTTPException(status_code=504)
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/seen/timeout")
def seen_timeout(user=Depends(ask_seen_timeout)):
    return {}


def ask_seen_cookie(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/session", cookies={"session": request.cookies.get("session")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/seen/cookie")
def seen_cookie(user=Depends(ask_seen_cookie)):
    return {}


def ask_seen_requests(request: Request):
    r = requests.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if not r.ok:
        raise HTTPException(status_code=401)


@app.get("/seen/requests")
def seen_requests(user=Depends(ask_seen_requests)):
    return {}


async def ask_seen_aiohttp(request: Request):
    async with aiohttp.ClientSession() as client:
        async with client.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")}) as r:
            if r.status != 200:
                raise HTTPException(status_code=401)


@app.get("/seen/aiohttp")
def seen_aiohttp(user=Depends(ask_seen_aiohttp)):
    return {}


async def ask_seen_own_client(request: Request):
    async with httpx.AsyncClient(timeout=5) as client:
        r = await client.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/seen/own-client")
def seen_own_client(user=Depends(ask_seen_own_client)):
    return {}


def ask_seen_bearer(request: Request):
    token = request.cookies.get("session")
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": f"Bearer {token}", "Accept": "application/json"})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/seen/bearer")
def seen_bearer(user=Depends(ask_seen_bearer)):
    return {}


def ask_seen_all_headers(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers=request.headers)
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/seen/all-headers")
def seen_all_headers(user=Depends(ask_seen_all_headers)):
    return {}


def ask_unknown_chain_without_header(request: Request):
    r = requests.get(f"{USERS_URL}/seen/chain", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code in (401, 403):
        raise HTTPException(status_code=401)


@app.get("/unknown/chain-without-header")
def unknown_chain_without_header(user=Depends(ask_unknown_chain_without_header)):
    return {}


def ask_seen_chain(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/chain", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/seen/chain")
def seen_chain(user=Depends(ask_seen_chain)):
    return {}


def ask_seen_keyed_cache(request: Request):
    token = request.headers.get("Authorization")
    known = CACHE.get(token)
    if known:
        return known
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    CACHE[token] = r.json()


@app.get("/seen/keyed-cache")
def seen_keyed_cache(user=Depends(ask_seen_keyed_cache)):
    return {}


def ask_unknown_raised(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    r.raise_for_status()


@app.get("/unknown/raised")
def unknown_raised(user=Depends(ask_unknown_raised)):
    return {}


def ask_unknown_open(request: Request):
    try:
        r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    except httpx.RequestError:
        return None
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/open")
def unknown_open(user=Depends(ask_unknown_open)):
    return {}


def ask_unknown_open_timeout(request: Request):
    try:
        r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    except httpx.TimeoutException:
        return None
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/open-timeout")
def unknown_open_timeout(user=Depends(ask_unknown_open_timeout)):
    return {}


def ask_unknown_open_any(request: Request):
    try:
        r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
        if r.status_code != 200:
            raise HTTPException(status_code=401)
    except Exception:
        return None


@app.get("/unknown/open-any")
def unknown_open_any(user=Depends(ask_unknown_open_any)):
    return {}


def ask_unknown_only_403(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code == 403:
        raise HTTPException(status_code=401)


@app.get("/unknown/only-403")
def unknown_only_403(user=Depends(ask_unknown_only_403)):
    return {}


def ask_unknown_server_error(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code >= 500:
        raise HTTPException(status_code=401)


@app.get("/unknown/server-error")
def unknown_server_error(user=Depends(ask_unknown_server_error)):
    return {}


def ask_unknown_body(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if not r.json()["active"]:
        raise HTTPException(status_code=401)


@app.get("/unknown/body")
def unknown_body(user=Depends(ask_unknown_body)):
    return {}


def ask_unknown_own_key(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization"), "X-Service-Key": SERVICE_KEY})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/own-key")
def unknown_own_key(user=Depends(ask_unknown_own_key)):
    return {}


def ask_unknown_own_fallback(request: Request):
    token = request.headers.get("Authorization") or SERVICE_KEY
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": token, "Cookie": request.headers.get("Cookie")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/own-fallback")
def unknown_own_fallback(user=Depends(ask_unknown_own_fallback)):
    return {}


def ask_unknown_own_default(request: Request):
    token = request.headers.get("Authorization", SERVICE_KEY)
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/own-default")
def unknown_own_default(user=Depends(ask_unknown_own_default)):
    return {}


def ask_unknown_own_mixed(request: Request):
    token = request.headers.get("Authorization")
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": f"{SERVICE_KEY}:{token}"})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/own-mixed")
def unknown_own_mixed(user=Depends(ask_unknown_own_mixed)):
    return {}


def ask_unknown_own_auth(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")}, auth=("gateway", SERVICE_KEY))
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/own-auth")
def unknown_own_auth(user=Depends(ask_unknown_own_auth)):
    return {}


def ask_unknown_unread_header(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization"), "X-Caller": settings.caller})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/unread-header")
def unknown_unread_header(user=Depends(ask_unknown_unread_header)):
    return {}


def ask_unknown_unread_headers(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={**settings.headers, "Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/unread-headers")
def unknown_unread_headers(user=Depends(ask_unknown_unread_headers)):
    return {}


def ask_unknown_other_option(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")}, transport=settings.transport)
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/other-option")
def unknown_other_option(user=Depends(ask_unknown_other_option)):
    return {}


def ask_unknown_in_query(request: Request):
    token = request.headers.get("Authorization")
    r = httpx.get(f"{USERS_URL}/seen/verify", params={"token": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/in-query")
def unknown_in_query(user=Depends(ask_unknown_in_query)):
    return {}


def ask_unknown_in_body(request: Request):
    token = request.headers.get("Authorization")
    r = httpx.post(f"{USERS_URL}/seen/verify", json={"token": token})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/in-body")
def unknown_in_body(user=Depends(ask_unknown_in_body)):
    return {}


def ask_unknown_shared_client(request: Request):
    r = SHARED.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/shared-client")
def unknown_shared_client(user=Depends(ask_unknown_shared_client)):
    return {}


def ask_unknown_client_headers(request: Request):
    with httpx.Client(headers={"X-Service-Key": SERVICE_KEY}) as client:
        r = client.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/client-headers")
def unknown_client_headers(user=Depends(ask_unknown_client_headers)):
    return {}


def ask_unknown_client_changed(request: Request):
    client = requests.Session()
    client.headers.update({"X-Service-Key": SERVICE_KEY})
    r = client.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/client-changed")
def unknown_client_changed(user=Depends(ask_unknown_client_changed)):
    return {}


def ask_unknown_any_value(request: Request):
    token = request.headers.get("Authorization")
    r = httpx.get(f"{USERS_URL}/seen/any-value", headers={"Authorization": f"Bearer {token}"})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/any-value")
def unknown_any_value(user=Depends(ask_unknown_any_value)):
    return {}


def ask_unknown_asks_open(request: Request):
    r = httpx.get(f"{USERS_URL}/none/profile", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/asks-open")
def unknown_asks_open(user=Depends(ask_unknown_asks_open)):
    return {}


def ask_unknown_asks_unknown(request: Request):
    r = httpx.get(f"{USERS_URL}/unknown/status", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/asks-unknown")
def unknown_asks_unknown(user=Depends(ask_unknown_asks_unknown)):
    return {}


def ask_unknown_asks_page(request: Request):
    r = httpx.get(f"{USERS_URL}/seen/page", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/asks-page")
def unknown_asks_page(user=Depends(ask_unknown_asks_page)):
    return {}


def ask_unknown_asks_marked(request: Request):
    r = httpx.get(f"{USERS_URL}/unknown/marked", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/asks-marked")
def unknown_asks_marked(user=Depends(ask_unknown_asks_marked)):
    return {}


def ask_unknown_external(request: Request):
    r = httpx.get(f"https://tenant.auth0.com/userinfo", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/external")
def unknown_external(user=Depends(ask_unknown_external)):
    return {}


def ask_unknown_unplaced(request: Request):
    r = httpx.get(f"{UNSET_URL}/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/unplaced")
def unknown_unplaced(user=Depends(ask_unknown_unplaced)):
    return {}


def ask_unknown_several(request: Request):
    if request.query_params.get("full"):
        r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    else:
        r = httpx.get(f"{USERS_URL}/none/profile", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/several")
def unknown_several(user=Depends(ask_unknown_several)):
    return {}


def ask_seen_several(request: Request):
    if request.query_params.get("full"):
        r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    else:
        r = httpx.get(f"{AUTH_URL}/seen/token", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/seen/several")
def seen_several(user=Depends(ask_seen_several)):
    return {}


def ask_unknown_loop(request: Request):
    r = httpx.get(f"{USERS_URL}/unknown/loop-back", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/loop")
def unknown_loop(user=Depends(ask_unknown_loop)):
    return {}


def ask_unknown_cached(request: Request):
    known = CACHE.get("user")
    if known:
        return known
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/cached")
def unknown_cached(user=Depends(ask_unknown_cached)):
    return {}


def ask_unknown_cached_refusal(request: Request):
    token = request.headers.get("Authorization")
    known = CACHE.get(token)
    if known:
        return known
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": token})
    CACHE[token] = r.json()
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/cached-refusal")
def unknown_cached_refusal(user=Depends(ask_unknown_cached_refusal)):
    return {}


def ask_unknown_some_paths(request: Request):
    if request.url.path.startswith("/public"):
        return None
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


@app.get("/unknown/some-paths")
def unknown_some_paths(user=Depends(ask_unknown_some_paths)):
    return {}


def ask_seen_lru_cache(request: Request):
    return user_of(request.headers.get("Authorization"))


@app.get("/seen/lru-cache")
def seen_lru_cache(user=Depends(ask_seen_lru_cache)):
    return {}


def ask_unknown_decorated(request: Request):
    return cached_user(request.headers.get("Authorization"))


@app.get("/unknown/decorated")
def unknown_decorated(user=Depends(ask_unknown_decorated)):
    return {}


@app.get("/seen/handed-on")
def handed_on(request: Request):
    """The service behind does the check: its status is handed on."""
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    return Response(content=r.content, status_code=r.status_code)


@app.get("/unknown/late")
def late(request: Request):
    db.orders.insert({"seen": True})
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return {}


@app.get("/unknown/written")
def written(request: Request):
    """It changes another service before it asks."""
    httpx.post(f"{ORDERS_URL}/none/orders/new", json={"seen": True})
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": request.headers.get("Authorization")})
    if r.status_code != 200:
        raise HTTPException(status_code=401)
    return {}


def scheme_heeded(token: str = Depends(scheme)):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": f"Bearer {token}"})
    if r.status_code != 200:
        raise HTTPException(status_code=401)


def scheme_ignored(token: str = Depends(scheme)):
    r = httpx.get(f"{USERS_URL}/seen/verify", headers={"Authorization": f"Bearer {token}"})
    print(r.status_code)


@app.get("/seen/scheme", dependencies=[Depends(scheme_heeded)])
def seen_scheme():
    return {}


@app.get("/unknown/scheme-ignored", dependencies=[Depends(scheme_ignored)])
def unknown_scheme():
    return {}


@app.get("/none/open")
def none_open():
    return httpx.get(f"{ORDERS_URL}/none/orders").json()


@app.get("/seen/orders")
def seen_orders(user=Depends(ask_seen_status)):
    return httpx.get(f"{ORDERS_URL}/none/orders").json()


@app.get("/unknown/orders")
def unknown_orders(user=Depends(ask_unknown_open)):
    return httpx.get(f"{ORDERS_URL}/none/orders").json()


@app.get("/seen/refunds")
def seen_refunds(user=Depends(ask_seen_status)):
    return httpx.get(f"{ORDERS_URL}/none/refunds").json()


@app.get("/seen/avatar")
def seen_avatar(user=Depends(ask_seen_status)):
    return httpx.get(f"{USERS_URL}/none/avatar").json()


@app.get("/seen/stock")
def seen_stock(user=Depends(ask_seen_status)):
    return httpx.get(f"{STOCK_URL}/none/stock").json()
