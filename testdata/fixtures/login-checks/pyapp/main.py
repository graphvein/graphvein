from fastapi import APIRouter, Depends, FastAPI, HTTPException, Request
from fastapi.middleware.cors import CORSMiddleware

from .auth import Needs, admin, api_key, current_user, database, from_header, from_request, maybe_user, role, strict_user
from .base import language

app = FastAPI()
app.add_middleware(CORSMiddleware, allow_origins=["*"])


class SizeLimit:
    """A plain ASGI middleware that asks for no login."""

    def __init__(self, app, limit: int = 10):
        self.app = app
        self.limit = limit

    async def __call__(self, scope, receive, send):
        for name, value in scope["headers"]:
            if name == b"content-length" and int(value) > self.limit:
                await send({"type": "http.response.start", "status": 413, "headers": []})
                return
        await self.app(scope, receive, send)


app.add_middleware(SizeLimit, limit=100)


class TokenWatch:
    """It reads the token for a log line and lets every request on."""

    def __init__(self, app):
        self.inner = app

    async def __call__(self, scope, receive, send):
        headers = dict(scope["headers"])
        user = headers.get(b"authorization")
        print("user key", user)
        await self.inner(scope, receive, send)


app.add_middleware(TokenWatch)


@app.middleware("http")
async def timing(request: Request, call_next):
    response = await call_next(request)
    response.headers["X-Time"] = "1"
    return response


@app.get("/none/open")
def open_route(db=Depends(database)):
    return {}


@app.get("/none/optional")
def optional(user=Depends(maybe_user)):
    return {"user": user}


@app.get("/seen/user")
def user_route(user=Depends(current_user)):
    return user


@app.get("/seen/admin", dependencies=[Depends(admin)])
def admin_route():
    return {}


@app.get("/seen/strict")
def strict(user=Depends(strict_user)):
    return user


@app.get("/seen/header")
def header(user=Depends(from_header)):
    return {}


@app.get("/seen/request")
def request_route(user=Depends(from_request)):
    return {}


@app.get("/seen/role")
def role_route(user=Depends(role("editor"))):
    return {}


@app.get("/seen/needs")
def needs(user=Depends(Needs("editor"))):
    return {}


@app.get("/seen/handler")
def in_handler(request: Request):
    if "authorization" not in request.headers:
        raise HTTPException(status_code=401)
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)
    return {}


@app.get("/unknown/presence")
def presence(key=Depends(api_key)):
    return {}


@app.post("/unknown/login")
def login(body: dict):
    if body.get("password") != "x":
        raise HTTPException(status_code=401)
    return {}


router = APIRouter(prefix="/seen/router", dependencies=[Depends(current_user)])


@router.get("/a")
def below():
    return {}


app.include_router(router)


from .classes import public_router, staff_router, user_router  # noqa: E402

app.include_router(user_router)
app.include_router(staff_router)
app.include_router(public_router)


@app.get("/none/star", dependencies=[Depends(language)])
def star():
    """The package takes the dependency over with a star import."""
    return {}
