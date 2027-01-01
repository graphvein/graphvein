import asyncio
import functools

from fastapi import APIRouter, Depends, FastAPI, HTTPException, Request

app = FastAPI()


async def check(request: Request):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


async def role(request: Request, name: str = "a"):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


async def who(request: Request):
    return request.headers.get("authorization")


async def tick():
    await asyncio.sleep(0.001)


def handed(request: Request):
    return who(request)


class Guard:
    async def __call__(self, request: Request):
        if not request.headers.get("authorization"):
            raise HTTPException(status_code=401)


class Loose:
    def __call__(self, request: Request):
        return check(request)


class Service:
    async def must(self, request: Request):
        if not request.headers.get("authorization"):
            raise HTTPException(status_code=401)

    def also(self, request: Request):
        self.must(request)


service = Service()


def needs(fn):
    @functools.wraps(fn)
    async def inner(request: Request):
        check(request)
        return await fn(request)
    return inner


def needs_right(fn):
    @functools.wraps(fn)
    async def inner(request: Request):
        await check(request)
        return await fn(request)
    return inner


@app.get("/a1")
async def a1(request: Request):
    await asyncio.gather(check(request), return_exceptions=True)
    return []


@app.get("/a2")
async def a2(request: Request):
    await asyncio.gather(check(request), tick())
    return []


@app.get("/a3")
async def a3(request: Request):
    asyncio.create_task(check(request))
    return []


@app.get("/a4")
async def a4(request: Request):
    async with asyncio.TaskGroup() as tg:
        tg.create_task(check(request))
    return []


@app.get("/a5")
async def a5(request: Request):
    t = asyncio.create_task(check(request))
    try:
        await t
    except HTTPException:
        pass
    return []


@app.get("/a6")
async def a6(request: Request):
    t = check(request)
    try:
        await t
    except HTTPException:
        pass
    return []


@app.get("/a7")
async def a7(request: Request):
    await asyncio.wait([asyncio.create_task(check(request))])
    return []


@app.get("/b1", dependencies=[Depends(lambda request: check(request))])
async def b1(request: Request):
    return []


def dep_lambda(name):
    return lambda request=Depends(who): request


@app.get("/b2", dependencies=[Depends(functools.partial(role, name="b"))])
async def b2():
    return []


@app.get("/b3", dependencies=[Depends(Guard())])
async def b3():
    return []


@app.get("/b4", dependencies=[Depends(Loose())])
async def b4():
    return []


@app.get("/b5")
async def b5(user=Depends(handed)):
    if not user:
        raise HTTPException(status_code=401)
    return []


@app.get("/b6")
async def b6(user=Depends(who)):
    if not user:
        raise HTTPException(status_code=401)
    return []


@app.get("/b7", dependencies=[Depends(service.must)])
async def b7():
    return []


@app.get("/b8", dependencies=[Depends(service.also)])
async def b8():
    return []


@app.get("/b9", dependencies=[Depends(handed)])
async def b9():
    return []


@app.get("/c1")
@needs
async def c1(request: Request):
    return []


@app.get("/c2")
@needs_right
async def c2(request: Request):
    return []


@app.get("/c3")
def c3(request: Request):
    asyncio.run(check(request))
    return []


@app.get("/c4")
def c4(request: Request):
    check(request)
    return []


@app.get("/c5")
async def c5(request: Request):
    user = who(request) or None
    if user is None:
        raise HTTPException(status_code=401)
    return []


@app.get("/c6")
async def c6(request: Request):
    if not (user := who(request)):
        raise HTTPException(status_code=401)
    return []


@app.get("/c7")
async def c7(request: Request):
    if not (user := await who(request)):
        raise HTTPException(status_code=401)
    return []


@app.get("/c8")
async def c8(request: Request):
    f = lambda: check(request)
    f()
    return []


@app.get("/c9")
async def c9(request: Request):
    f = lambda: check(request)
    await f()
    return []


@app.get("/d1")
async def d1(request: Request):
    request.state.user = who(request)
    if not request.state.user:
        raise HTTPException(status_code=401)
    return []


@app.get("/d2")
async def d2(request: Request):
    [check(request) for _ in range(1)]
    return []


@app.get("/d3")
async def d3(request: Request):
    [await check(request) for _ in range(1)]
    return []


@app.get("/d4")
async def d4(request: Request):
    async def go():
        await check(request)
    go()
    return []


@app.get("/d5")
async def d5(request: Request):
    async def go():
        await check(request)
    await go()
    return []


async def depgen(request: Request):
    check(request)
    yield 1


async def depgen_right(request: Request):
    await check(request)
    yield 1


@app.get("/d6", dependencies=[Depends(depgen)])
async def d6():
    return []


@app.get("/d7", dependencies=[Depends(depgen_right)])
async def d7():
    return []
