from fastapi import APIRouter, FastAPI, WebSocket

from app.extra import add_extra

app = FastAPI()
router = APIRouter(prefix="/r")


@router.get("/plain")
def plain():
    return "plain"


# P5: a websocket decorator on a read router.
@router.websocket("/ws")
async def ws(websocket: WebSocket):
    await websocket.accept()


# P1: a helper with one unconditional bound call at module level.
def setup(target: FastAPI) -> None:
    @target.get("/helper")
    def helper():
        return "helper"

    if target.debug:
        @target.get("/debug")
        def debug():
            return "debug"


# P2: a helper bound by two calls.
def setup_twice(target: APIRouter) -> None:
    @target.get("/twice")
    def twice():
        return "twice"


# P3: a helper no call binds.
def never(target: FastAPI) -> None:
    @target.get("/never")
    def nev():
        return "never"


# P4: a receiver no row reads.
def build():
    other = make_router()

    @other.get("/other")
    def o():
        return "other"

    return other


def make_router():
    return APIRouter()


# P6: a helper whose one bound call is in a started function.
def start():
    inner = FastAPI()
    add_extra(inner)
    return inner


setup(app)
setup_twice(router)
setup_twice(app)
app.include_router(router)
# P5: a websocket method.
app.add_api_websocket_route("/ws2", ws)
served = start()
