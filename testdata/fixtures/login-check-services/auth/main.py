from fastapi import FastAPI, HTTPException, Request

app = FastAPI()
TOKENS = {"t1": "ada"}


@app.get("/seen/token")
def token_check(request: Request):
    token = request.headers.get("Authorization")
    if token is None or token not in TOKENS:
        raise HTTPException(status_code=401)
    return {"user": TOKENS[token]}
