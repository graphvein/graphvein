"""A plain ASGI middleware that asks for a login."""

from fastapi import FastAPI
from starlette.datastructures import Headers
from starlette.responses import JSONResponse

app = FastAPI()


class TokenGate:
    def __init__(self, app):
        self.app = app

    async def __call__(self, scope, receive, send):
        if scope["type"] != "http":
            await self.app(scope, receive, send)
            return
        if not Headers(scope=scope).get("authorization"):
            await JSONResponse({"error": "login"}, status_code=401)(scope, receive, send)
            return
        await self.app(scope, receive, send)


app.add_middleware(TokenGate)


@app.get("/seen/asgi")
def gated():
    return {}
