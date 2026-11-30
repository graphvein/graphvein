from fastapi import APIRouter, FastAPI

module_conditional_app = FastAPI()
router = APIRouter(prefix="/module")
FLAG = False

# Module-level registrations under an `if`, in its else, in a loop and in
# an except clause are conditional (T092); one in a try body is not.
if FLAG:

    @router.get("/if")
    def module_if():
        return {}

else:

    @router.get("/else")
    def module_else():
        return {}


for _ in [1]:

    @router.get("/loop")
    def module_loop():
        return {}


try:

    @router.get("/try")
    def module_try():
        return {}

except ImportError:

    @router.get("/except")
    def module_except():
        return {}


@router.get("/plain")
def module_plain():
    return {}


module_conditional_app.include_router(router)
