from fastapi import FastAPI

app = FastAPI()


@app.get("/none/orders")
def orders():
    return []


@app.get("/none/refunds")
def refunds():
    return []


@app.get("/none/audit")
def audit():
    return []
