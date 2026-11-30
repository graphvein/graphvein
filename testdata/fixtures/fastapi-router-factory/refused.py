from fastapi import APIRouter, FastAPI

from factories import DEFAULT_PREFIX, Host, _register_jobs, compute_prefix, create_workflow_router, make_items

refused_app = FastAPI()

# The result bound to a name first.
bound = make_items(prefix="/bound")
refused_app.include_router(bound)


# A function-local include of a name bound in an if/else.
def build(flag):
    if flag:
        local = create_workflow_router(Host(), auto_register_job_routes=False, prefix="/local-a")
    else:
        local = create_workflow_router(Host(), auto_register_job_routes=False, prefix="/local-b")
    refused_app.include_router(local)


build(True)

# The helper call does not fold false (auto_register_job_routes defaults to True).
refused_app.include_router(create_workflow_router(Host()), prefix="/default-auto")


def two_returns(flag=False):
    router = APIRouter(prefix="/two-returns")

    @router.get("/x")
    def two_x():
        return {}

    if flag:
        return APIRouter()
    return router


refused_app.include_router(two_returns())


def passes_router():
    router = APIRouter(prefix="/passed")

    @router.get("/x")
    def passed_x():
        return {}

    _register_jobs(router, Host())
    return router


refused_app.include_router(passes_router())


def writes_prefix():
    router = APIRouter(prefix="/before")
    router.prefix = "/after"

    @router.get("/x")
    def after_x():
        return {}

    return router


refused_app.include_router(writes_prefix())


def rebinds():
    router = APIRouter(prefix="/rebound-one")
    router = APIRouter(prefix="/rebound-two")

    @router.get("/x")
    def rebound_x():
        return {}

    return router


refused_app.include_router(rebinds())


def two_routers():
    router = APIRouter(prefix="/two-routers")
    other = APIRouter(prefix="/other-router")

    @router.get("/x")
    def two_routers_x():
        return {}

    return router


refused_app.include_router(two_routers())


def unpacks(**options):
    router = APIRouter(prefix="/unpacks", **options)

    @router.get("/x")
    def unpacks_x():
        return {}

    return router


refused_app.include_router(unpacks())


def duplicate():
    router = APIRouter(prefix="/duplicate-one")

    @router.get("/x")
    def duplicate_one_x():
        return {}

    return router


def duplicate():
    router = APIRouter(prefix="/duplicate-two")

    @router.get("/x")
    def duplicate_two_x():
        return {}

    return router


refused_app.include_router(duplicate())

# Argument unpacking at the call.
refused_app.include_router(make_items(**{"prefix": "/splat"}))

# A supplied prefix no rule reads: a hop.
refused_app.include_router(make_items(prefix=compute_prefix()))


def literal_default(prefix=DEFAULT_PREFIX + "/default"):
    router = APIRouter(prefix=prefix)

    @router.get("/x")
    def literal_default_x():
        return {}

    return router


refused_app.include_router(literal_default())


def rebinds_prefix(prefix="/prefix-one"):
    prefix = "/prefix-two"
    router = APIRouter(prefix=prefix)

    @router.get("/x")
    def rebinds_prefix_x():
        return {}

    return router


refused_app.include_router(rebinds_prefix())


def interpolated(name):
    router = APIRouter(prefix=f"/{name}")

    @router.get("/x")
    def interpolated_x():
        return {}

    return router


refused_app.include_router(interpolated("interpolated"))


# A helper context (ADR 0019): the include is on a parameter receiver.
def install(target):
    target.include_router(make_items(prefix="/helper"))


install(refused_app)
