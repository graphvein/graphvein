import uvicorn
from fastapi import FastAPI

app = FastAPI()


@app.post("/events")
def receive(event: dict):
    return {"ok": True}


@app.get("/events")
def history():
    return []


if __name__ == "__main__":
    uvicorn.run(app, port=4005)
