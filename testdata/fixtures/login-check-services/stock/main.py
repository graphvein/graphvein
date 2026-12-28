from fastapi import FastAPI

app = FastAPI()


@app.get("/none/stock")
def stock():
    return []
