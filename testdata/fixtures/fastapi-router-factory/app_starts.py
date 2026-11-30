from fastapi import APIRouter, FastAPI

# Application factory starts (T092 Revision 3, rows FS-1 to FS-3): a
# module-level function whose own body a start runs once.
starts_app = FastAPI()
started = APIRouter(prefix="/started")


@started.get("/x")
def started_x():
    return {}


FLAG = False


# S1 (FS-1): called at module level with no argument: its include and the
# routes of its local app are unconditional.
def build():
    local = FastAPI()

    @local.get("/s1-local")
    def s1_local():
        return {}

    local.include_router(started, prefix="/s1")
    # S3: an include under an `if` in a started body stays conditional.
    if FLAG:
        local.include_router(started, prefix="/s3-if")
    return local


build()


# S2 (FS-1, transitive): outer() is started, and its unconditional call
# starts inner().
def inner():
    starts_app.include_router(started, prefix="/s2")


def outer():
    inner()
    # A call under an `if` in a started body is no start.
    if FLAG:
        guarded()


def guarded():
    starts_app.include_router(started, prefix="/s2-guarded")


outer()


# S4 (FS-3): `app = F()` at module level; the returned app is served.
def make_app():
    made = FastAPI()
    made.include_router(started, prefix="/s4")
    return made


s4_app = make_app()


# S5: calls no row starts; their includes stay conditional.
async def async_build():
    starts_app.include_router(started, prefix="/s5-async")


def generator_build():
    starts_app.include_router(started, prefix="/s5-generator")
    yield


def skip(function):
    return lambda: None


@skip
def decorated_build():
    starts_app.include_router(started, prefix="/s5-decorated")


def lambda_build():
    starts_app.include_router(started, prefix="/s5-lambda")


def and_build():
    starts_app.include_router(started, prefix="/s5-and")


def comprehension_build():
    starts_app.include_router(started, prefix="/s5-comprehension")


def if_build():
    starts_app.include_router(started, prefix="/s5-if")


def needs_argument(value):
    starts_app.include_router(started, prefix="/s5-needs-argument")


def proven_argument(target, extra=None):
    starts_app.include_router(started, prefix="/s5-proven-argument")


class Builder:
    def build(self):
        starts_app.include_router(started, prefix="/s5-method")


coroutine = async_build()
coroutine.close()
generator_build()
decorated_build()
later = lambda: lambda_build()  # noqa: E731
FLAG and and_build()
[comprehension_build() for _ in []]
if FLAG:
    if_build()
try:
    needs_argument()
except TypeError:
    pass
# Served (FastAPI runs the body), but a proven app as an argument is the
# ADR 0019 helper rule's, and proven_argument is no helper: conditional.
proven_argument(starts_app)
Builder().build()
