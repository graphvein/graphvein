from fastapi import FastAPI, Request, HTTPException, Depends, Header, APIRouter
from fastapi.responses import JSONResponse
from outside import cache, limiter
import os
app = FastAPI()
def unauthorized(): return HTTPException(status_code=401)
def deny(): return JSONResponse({"e": 1}, status_code=401)
async def check(request: Request):
    if not request.headers.get("authorization"): raise HTTPException(status_code=401)
def check_sync(request: Request):
    if not request.headers.get("authorization"): raise unauthorized()
def flag():
    if os.environ.get("A"): return "a"
    if os.environ.get("B"): return "b"
    if os.environ.get("C"): return "c"
    if os.environ.get("D"): return "open"
    return "strict"
@app.get("/p/noawait")
async def a(request: Request):
    check(request)
    return {"s": 1}
@app.get("/s/await")
async def b(request: Request):
    await check(request)
    return {"s": 1}
@app.get("/p/noraise")
async def c(request: Request):
    if not request.headers.get("authorization"): unauthorized()
    return {"s": 1}
@app.get("/p/noreturn")
async def d(request: Request):
    if not request.headers.get("authorization"): deny()
    return {"s": 1}
@app.get("/s/return")
async def e(request: Request):
    if not request.headers.get("authorization"): return deny()
    return {"s": 1}
@app.get("/p/try")
async def f(request: Request):
    try: check_sync(request)
    except HTTPException: pass
    return {"s": 1}
@app.get("/p/finally")
async def g(request: Request):
    try: check_sync(request)
    finally: return {"s": 1}
@app.get("/p/flag")
async def h(request: Request):
    if flag() == "open": return {"s": 1}
    check_sync(request)
    return {"s": 1}
@app.get("/p/plan")
async def i(request: Request):
    if cache.get("plan") is None: raise HTTPException(status_code=403)
    return {"s": 1}
def dep(auto_error: bool):
    def inner(request: Request):
        if not request.headers.get("authorization"):
            if auto_error: raise HTTPException(status_code=401)
            return None
        return 1
    return inner
@app.get("/p/dep")
async def j(u=Depends(dep(False))): return {"u": u}
@app.get("/s/dep")
async def k(u=Depends(dep(True))): return {"u": u}
@app.get("/p/hdr")
async def l(authorization: str = Header(None)): return {"u": authorization}
def make(prefix, deps=None):
    r = APIRouter(prefix=prefix, dependencies=deps or [])
    @r.get("/x")
    def x(): return 1
    return r
app.include_router(make("/p/mk"))
app.include_router(make("/s/mk", [Depends(check)]))
@app.get("/p/ret200")
async def m(request: Request):
    if not request.headers.get("authorization"): return JSONResponse({"e": 1})
    return {"s": 1}
