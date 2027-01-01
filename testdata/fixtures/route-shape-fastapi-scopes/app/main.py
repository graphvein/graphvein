"""Scopes that Security() asks for (row SH-F33)."""

from typing import Annotated

from fastapi import APIRouter, Depends, FastAPI, Security
from fastapi.security import HTTPBearer, OAuth2PasswordBearer

READ = "notes:read"

oauth2 = OAuth2PasswordBearer(tokenUrl="token", scopes={"notes:read": "Read", "notes:write": "Write"})
bearer = HTTPBearer()

app = FastAPI()


def user(token: str = Depends(oauth2)):
    return token


def writer(who: Annotated[str, Security(user, scopes=["notes:write"])]):
    return who


# The scheme itself, in a parameter.
@app.get("/parameter")
def parameter(token: Annotated[str, Security(oauth2, scopes=["notes:read", "notes:write"])]):
    return token


# Below a dependency: the scopes of every Security() on the way count.
@app.get("/nested")
def nested(who: Annotated[str, Security(user, scopes=["notes:read"])]):
    return who


@app.get("/nested-twice")
def nested_twice(who: Annotated[str, Security(writer, scopes=["notes:read", "notes:write"])]):
    return who


# In a dependencies= list.
@app.get("/listed", dependencies=[Security(user, scopes=["notes:read"])])
def listed():
    return {}


# The same scheme twice: both lists count.
@app.get("/both", dependencies=[Security(user, scopes=["notes:write"])])
def both(token: Annotated[str, Security(oauth2, scopes=["notes:read"])]):
    return token


@app.get("/both-plain", dependencies=[Depends(user)])
def both_plain(token: Annotated[str, Security(oauth2, scopes=["notes:read"])]):
    return token


# A scheme without scopes of its own keeps what the code writes.
@app.get("/bearer", dependencies=[Security(bearer, scopes=["admin"])])
def with_bearer():
    return {}


@app.get("/empty", dependencies=[Security(user, scopes=[])])
def empty():
    return {}


@app.get("/plain", dependencies=[Security(user)])
def plain():
    return {}


# Scopes that are not written as text: no requirement is stated.
@app.get("/named", dependencies=[Security(user, scopes=[READ])])
def named():
    return {}


OPTIONS = {"scopes": ["notes:read"]}


@app.get("/unpacked", dependencies=[Security(user, **OPTIONS)])
def unpacked():
    return {}


# A list of the router adds to the route's own.
router = APIRouter(prefix="/router", dependencies=[Security(user, scopes=["notes:read"])])


@router.get("/own", dependencies=[Security(user, scopes=["notes:write"])])
def own():
    return {}


app.include_router(router)
