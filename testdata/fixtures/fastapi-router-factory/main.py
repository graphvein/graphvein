from fastapi import APIRouter, FastAPI

from factories import DEFAULT_PREFIX, Host, create_workflow_router, make_flags, make_items, make_order, reassigned

app = FastAPI()

# Default prefix, a supplied literal and a stable module literal: three
# instances of one router, one path chain each.
app.include_router(make_items(), prefix="/v1")
app.include_router(make_items(prefix="/other"))
app.include_router(make_items(prefix=DEFAULT_PREFIX))

# The langflow shape: the helper call folds false for this instance.
api = APIRouter(prefix="/api")
v2 = APIRouter(prefix="/v2")
v2.include_router(create_workflow_router(Host(), guard=False, auto_register_job_routes=False))

# Competitor: a module router serving the job routes below the same prefix.
jobs = APIRouter(prefix="/workflows")


@jobs.get("")
def job_list():
    return []


@jobs.post("/stop")
def job_stop():
    return {}


v2.include_router(jobs)
api.include_router(v2)
app.include_router(api)

# Registrations folded false, true and unknown.
app.include_router(make_flags(Host()))
app.include_router(reassigned())

# A parameter route included before a literal route of another router.
app.include_router(make_order())
literal = APIRouter(prefix="/order")


@literal.get("/fixed")
def order_fixed():
    return {}


app.include_router(literal)
