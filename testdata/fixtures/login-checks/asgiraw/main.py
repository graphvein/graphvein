"""A plain ASGI middleware that looks for a token among the raw headers."""

from fastapi import FastAPI

app = FastAPI()


class RawGate:
    def __init__(self, app):
        self.app = app

    async def __call__(self, scope, receive, send):
        for name, value in scope["headers"]:
            if name == b"x-gate" and value:
                await self.app(scope, receive, send)
                return
        await send({"type": "http.response.start", "status": 401, "headers": []})
        await send({"type": "http.response.body", "body": b""})


app.add_middleware(RawGate)


@app.get("/unknown/asgi/raw")
def raw():
    return {}
