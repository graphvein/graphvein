import os
import uvicorn
from fastapi import FastAPI

app = FastAPI()


@app.get("/b/items")
def items():
    return []


if __name__ == "__main__":
    uvicorn.run("main:app", port=int(os.getenv("PORT", "8002")))
