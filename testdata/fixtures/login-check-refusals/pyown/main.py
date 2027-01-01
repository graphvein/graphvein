from fastapi import FastAPI, HTTPException, Request
from fastapi.responses import JSONResponse
from answers import denied, make, check

app = FastAPI()
ANSWERS = {"no": JSONResponse({}, 401)}
no_login = HTTPException(401)
no_answer = JSONResponse({}, status_code=401)


class Problem:
    def __init__(self, code):
        self.code = code

    def to_response(self):
        return JSONResponse({}, status_code=self.code)


@app.get("/unknown/constant")
def constant(request: Request):
    if not request.headers.get("authorization"):
        return no_answer
    return []


@app.get("/seen/raised")
def raised(request: Request):
    if not request.headers.get("authorization"):
        raise no_login
    return []


@app.get("/unknown/table")
def table(request: Request):
    if not request.headers.get("authorization"):
        return ANSWERS["no"]
    return []


@app.get("/unknown/problem")
def problem(request: Request):
    if not request.headers.get("authorization"):
        return Problem(401).to_response()
    return []


@app.get("/unknown/made")
def made(request: Request):
    answer = []
    if not request.headers.get("authorization"):
        answer = make()
    return answer


@app.get("/unknown/imported")
def imported(request: Request):
    if not request.headers.get("authorization"):
        return denied
    return []


@app.get("/unknown/headers")
def headers(request: Request):
    check(request.headers)
    return []


@app.get("/unknown/headersvalue")
def headersvalue(request: Request):
    ok = check(request.headers)
    return ok


@app.get("/unknown/tuple")
def tuple_(request: Request):
    if not request.headers.get("authorization"):
        return JSONResponse({}, status_code=make())
    return []
