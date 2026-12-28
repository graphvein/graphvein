from typing import Annotated

import jwt
from fastapi import Depends, Header, HTTPException, Request, status
from fastapi.security import APIKeyHeader, OAuth2PasswordBearer

oauth = OAuth2PasswordBearer(tokenUrl="login")
optional_oauth = OAuth2PasswordBearer(tokenUrl="login", auto_error=False)
api_key = APIKeyHeader(name="X-API-Key")


def current_user(token: Annotated[str, Depends(oauth)]):
    try:
        return jwt.decode(token, "secret", algorithms=["HS256"])
    except jwt.InvalidTokenError:
        raise HTTPException(status_code=status.HTTP_401_UNAUTHORIZED, detail="login")


def admin(user=Depends(current_user)):
    if not user.get("admin"):
        raise HTTPException(403)
    return user


def maybe_user(token: str | None = Depends(optional_oauth)):
    if token is None:
        return None
    return jwt.decode(token, "secret", algorithms=["HS256"])


def strict_user(user=Depends(maybe_user)):
    if not user:
        raise HTTPException(status_code=401)
    return user


def from_header(authorization: str | None = Header(default=None)):
    if not authorization:
        raise HTTPException(status_code=401)
    return authorization


def from_request(request: Request):
    if request.headers.get("authorization") is None:
        raise HTTPException(status_code=401)


def role(name: str):
    def check(user=Depends(current_user)):
        if user["role"] != name:
            raise HTTPException(status_code=403)
        return user

    return check


class Needs:
    def __init__(self, name: str):
        self.name = name

    def __call__(self, user=Depends(current_user)):
        if user["role"] != self.name:
            raise HTTPException(status_code=403)


def database():
    db = object()
    try:
        yield db
    finally:
        del db


no_login = HTTPException(status_code=status.HTTP_401_UNAUTHORIZED, detail="login")


def session_token(request: Request, token: str | None = Depends(optional_oauth)):
    if token is None and "session" in request.cookies:
        return request.cookies.get("session", "")
    return token or ""


def session_user(token: str = Depends(session_token)):
    try:
        return jwt.decode(token, "secret", algorithms=["HS256"])
    except jwt.InvalidTokenError as e:
        raise no_login from e


def needs(name: str):
    """Written in a list of dependencies as needs("editor")."""
    return Depends(Needs(name))
