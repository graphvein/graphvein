import uvicorn
from fastapi import FastAPI

PORT = 9000

app = FastAPI()


@app.get("/orders")
def orders():
    return []


if __name__ == "__main__":
    uvicorn.run(
        app,
        host="0.0.0.0",
        port=PORT,
    )
