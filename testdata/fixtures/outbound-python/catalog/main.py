from fastapi import FastAPI

app = FastAPI()


@app.get("/items")
def list_items():
    return []


@app.get("/items/{item_id}")
def get_item(item_id: int):
    return {}


@app.get("/api/items/{item_id}")
def get_api_item(item_id: int):
    return {}


@app.get("/api/stock")
def stock():
    return {}


@app.post("/api/reserve")
def reserve():
    return {}


@app.get("/health")
def health():
    return {}
