from fastapi import FastAPI, HTTPException, Request

from pytwo.guard import guard, on_condition
from pytwo.inner import inner

app = FastAPI()
guard(app)
app.mount("/inner", inner)

settings_open = FastAPI()
on_condition(settings_open)


@app.get("/seen/two-admin")
def admin():
    return {}


@settings_open.get("/unknown/condition")
def condition():
    return {}


late = FastAPI()


@late.middleware("http")
async def signs_in_guests(request: Request, call_next):
    request.state.user = {"name": "guest"}
    return await call_next(request)


@late.get("/none/guest")
def as_guest(request: Request):
    if not request.state.user:
        raise HTTPException(status_code=401)
    return {}
