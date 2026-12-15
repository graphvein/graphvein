from fastapi import FastAPI

app = FastAPI()


@app.get("/api/v1/users/")
def users():
    return []


@app.get("/api/v1/shared/ping")
def ping():
    return {}


@app.get("/api/v1/items")
def items():
    return []


@app.get("/api/v1/tags")
def tags():
    return []


@app.get("/api/v1/orders")
def orders():
    return []


@app.get("/api/v1/both")
def both():
    return []


@app.get("/api/v1/star")
def star():
    return []


@app.get("/api/v1/lib")
def lib():
    return []
