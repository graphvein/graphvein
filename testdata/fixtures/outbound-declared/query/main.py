import os

import requests
import uvicorn
from fastapi import FastAPI

app = FastAPI()


@app.post("/events")
def receive(event: dict):
    return {"ok": True}


def sync():
    return requests.get(os.environ["EVENTS_API"] + "/events").json()


if __name__ == "__main__":
    uvicorn.run(app, port=4002)
