import os

import requests
import uvicorn
from fastapi import FastAPI

app = FastAPI()
B_URL = os.getenv("B_URL", "http://localhost:8002")


@app.get("/a/ping")
def ping():
    # SI-15: localhost on another service's port, on one machine.
    requests.get("http://localhost:8002/b/items")
    # A private address: the one service listening on 8002.
    requests.get("http://10.0.0.7:8002/b/items")
    # A code default naming a local host (SI-15 under SI-V3).
    requests.get(f"{B_URL}/b/items")
    # No program listens on 8003.
    requests.get("http://localhost:8003/c")
    # Two programs listen on 8004.
    requests.get("http://printer.local:8004/status")
    return {}


if __name__ == "__main__":
    uvicorn.run(app, host="127.0.0.1", port=8001)
