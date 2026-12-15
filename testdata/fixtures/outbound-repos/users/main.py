from fastapi import FastAPI

app = FastAPI()


@app.get("/users/me")
def me():
    return {}


@app.get("/users/{user_id}")
def get_user(user_id: int):
    return {}
