from fastapi import APIRouter, Depends, FastAPI, HTTPException, Request

app = FastAPI()
items = APIRouter()
deep = APIRouter()


def need(request: Request):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


@items.get("/x")
def x():
    return []


@deep.get("/y")
def y():
    return []


items.include_router(deep, prefix="/deep")
app.include_router(items, prefix="/open")
app.include_router(items, prefix="/shut", dependencies=[Depends(need)])
app.include_router(deep, prefix="/deep2", dependencies=[Depends(need)])
