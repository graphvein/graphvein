from fastapi import FastAPI, HTTPException, Request
from fastapi.responses import JSONResponse

app = FastAPI()
other = FastAPI()


async def check(request: Request):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


async def allowed(request: Request):
    return bool(request.headers.get("authorization"))


@app.middleware("http")
async def guard(request: Request, call_next):
    if not allowed(request):
        return JSONResponse(status_code=401, content={})
    return await call_next(request)


@other.middleware("http")
async def guard2(request: Request, call_next):
    if not await allowed(request):
        return JSONResponse(status_code=401, content={})
    return await call_next(request)


@app.get("/a1")
async def a1():
    return []


@other.get("/a2")
async def a2():
    return []


app.mount("/o", other)
