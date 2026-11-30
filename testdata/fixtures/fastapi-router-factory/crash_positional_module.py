from fastapi import APIRouter, FastAPI

crash_positional_module_app = FastAPI()

# A module-level APIRouter with a positional argument raises TypeError at
# import: no router (general recognition, T092).
router = APIRouter("/positional-module")


@router.get("/x")
def positional_module_x():
    return {}


crash_positional_module_app.include_router(router)
