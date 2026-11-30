from fastapi import APIRouter, FastAPI

built = APIRouter(prefix="/built")


@built.get("/x")
def built_x():
    return {}


# An app factory an ASGI server's factory option would start (uvicorn
# --factory): nothing here calls it, so its include is conditional and
# every path through it is kept (T092 Revision 2).
def create_app():
    local = FastAPI()
    local.include_router(built)
    return local


app_factory_app = FastAPI()


# An ADR 0019 helper called with a proven app: unconditional.
def install(target):
    target.include_router(built, prefix="/helper-built")


install(app_factory_app)


# Called at module level, no argument: started (FS-1), unconditional.
def setup():
    app_factory_app.include_router(built, prefix="/setup-built")


setup()

FLAG = False

# A class body under a false module-level `if` and in a loop: its
# registrations are conditional (T092 Revision 2).
if FLAG:

    class Hidden:
        @built.get("/hidden-class")
        def hidden_class():
            return {}


for _ in [1]:

    class Looped:
        @built.get("/looped-class")
        def looped_class():
            return {}
