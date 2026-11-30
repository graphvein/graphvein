from fastapi import APIRouter, FastAPI

crash_raise_app = FastAPI()


# An own raise outside a false-folded `if` refuses the factory (FR-1).
def raises_when_off(enabled=True):
    router = APIRouter(prefix="/raise")
    if not enabled:
        raise RuntimeError("off")

    @router.get("/x")
    def raise_x():
        return {}

    return router


crash_raise_app.include_router(raises_when_off(enabled=False))
