from fastapi import APIRouter, Depends, FastAPI, HTTPException, Request


def require_user(request: Request):
    if not request.headers.get("authorization"):
        raise HTTPException(status_code=401)


items = APIRouter()


@items.get("/items/{item_id}")
def list_items():
    return []


app = FastAPI()
app.include_router(items, prefix="/seen", dependencies=[Depends(require_user)])
app.include_router(items, prefix="/none")
