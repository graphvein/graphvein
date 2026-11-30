from fastapi import APIRouter, FastAPI

function_bodies_app = FastAPI()
router = APIRouter(prefix="/bodies")


# Never called: FastAPI never registers the route; Graphvein keeps the
# path, conditional (T092 Revision 1).
def never_called():
    @router.get("/never")
    def bodies_never():
        return {}


# Called at module level, no argument: started (FS-1), unconditional.
def setup():
    @router.get("/setup")
    def bodies_setup():
        return {}


setup()


# An ADR 0019 helper called with a proven app: unconditional.
def install(target):
    @router.get("/installed")
    def bodies_installed():
        return {}

    target.include_router(router)


install(function_bodies_app)


# A nested function inside the called helper is not called: conditional.
def install_nested(target):
    def inner():
        @router.get("/nested")
        def bodies_nested():
            return {}

    target.include_router(router, prefix="/again")


install_nested(function_bodies_app)


# A local app in a function never called: conditional.
def make_app():
    local_app = FastAPI()

    @local_app.get("/local-app")
    def bodies_local_app():
        return {}

    return local_app


# A class body at module level runs at import: unconditional.
class Views:
    @router.get("/class-body")
    def bodies_class_body():
        return {}
