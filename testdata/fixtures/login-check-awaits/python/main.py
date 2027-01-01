import asyncio

from fastapi import Depends, FastAPI, HTTPException, Request

app = FastAPI()


async def check(request: Request):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


def same(request: Request):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


async def who(request: Request):
    return request.headers.get("authorization")


def passed(request: Request):
    return check(request)


@app.get("/a1")
async def a1(request: Request):
    check(request)
    return []


@app.get("/a2")
async def a2(request: Request):
    await check(request)
    return []


@app.get("/a3")
async def a3(request: Request):
    user = who(request)
    if not user:
        raise HTTPException(status_code=401)
    return []


@app.get("/a4")
async def a4(request: Request):
    user = await who(request)
    if not user:
        raise HTTPException(status_code=401)
    return []


@app.get("/a5")
async def a5(request: Request):
    passed(request)
    return []


@app.get("/a6")
async def a6(request: Request):
    await passed(request)
    return []


@app.get("/a7")
async def a7(request: Request):
    await asyncio.gather(check(request), asyncio.sleep(0))
    return []


@app.get("/a8")
async def a8(request: Request):
    task = asyncio.create_task(check(request))
    await task
    return []


@app.get("/a9")
async def a9(request: Request):
    asyncio.create_task(check(request))
    return []


@app.get("/b1")
def b1(request: Request):
    try:
        same(request)
    finally:
        return []


@app.get("/b2")
def b2(request: Request):
    try:
        same(request)
    finally:
        print("x")
    return []


@app.get("/b3")
def b3(request: Request):
    try:
        same(request)
    except ValueError:
        return [1]
    finally:
        return []


@app.get("/b4")
def b4(request: Request):
    while True:
        try:
            same(request)
        finally:
            break
    return []


@app.get("/b5", dependencies=[Depends(check)])
def b5():
    return []


@app.get("/b6", dependencies=[Depends(passed)])
def b6():
    return []


@app.get("/b7")
def b7(request: Request):
    asyncio.run(check(request))
    return []


@app.get("/b8")
async def b8(request: Request):
    if not (user := await who(request)):
        raise HTTPException(status_code=401)
    return [user]
