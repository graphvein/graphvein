from fastapi import FastAPI

from factories import make_items

crash_prefix_app = FastAPI()

# APIRouter asserts that a prefix starts with "/".
crash_prefix_app.include_router(make_items(prefix="items"))
