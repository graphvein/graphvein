from fastapi import APIRouter, FastAPI

crash_assert_app = FastAPI()


# An own assert outside a false-folded `if` refuses the factory (FR-1).
def asserts_prefix(prefix="items"):
    assert prefix.startswith("/"), "prefix"
    router = APIRouter(prefix=prefix)

    @router.get("/x")
    def assert_x():
        return {}

    return router


crash_assert_app.include_router(asserts_prefix())
