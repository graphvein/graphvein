from fastapi import FastAPI, HTTPException, Request
from tenacity import retry_call

app = FastAPI()


def look(session, request):
    if session.count() == 9:
        return False
    return bool(request.headers.get("authorization"))


@app.get("/retry")
def retry(request: Request):
    if not retry_call(lambda session: look(session, request)):
        raise HTTPException(status_code=401)
    return []


@app.get("/raises")
def raises(request: Request):
    def check(session):
        session.begin()
        if not request.headers.get("authorization"):
            raise HTTPException(status_code=401)

    retry_call(check)
    return []


@app.get("/open")
def open_(request: Request):
    return retry_call(lambda session: session.count())
