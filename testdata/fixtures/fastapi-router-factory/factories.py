from fastapi import APIRouter

DEFAULT_PREFIX = "/const"


class Host:
    flag = True


def compute_prefix():
    return "/computed"


def make_items(*, prefix: str = "/items"):
    router = APIRouter(prefix=prefix)

    @router.get("")
    def list_items():
        return []

    @router.get("/{item_id}")
    def get_item(item_id: int):
        return {"id": item_id}

    return router


def _register_jobs(router, host):
    @router.get("/status")
    def job_status():
        return {}


def create_workflow_router(host, *, prefix: str = "/workflows", guard: bool = True, auto_register_job_routes: bool = True):
    dependencies = [] if guard else []
    router = APIRouter(prefix=prefix, tags=["Workflow"], dependencies=dependencies)

    @router.post("")
    async def execute_workflow(mode: str = "sync"):
        if mode == "stream":
            return {"stream": True}
        return {"sync": True}

    if host.flag and auto_register_job_routes:
        _register_jobs(router, host)

    return router


def make_flags(host, a=True, b=False, c=None, prefix="/flags"):
    router = APIRouter(prefix=prefix)

    if a:

        @router.get("/a-true")
        def a_true():
            return {}

    if b:

        @router.get("/b-false")
        def b_false():
            return {}

    if not b:

        @router.get("/not-b")
        def not_b():
            return {}

    if a or host.flag:

        @router.get("/or-true")
        def or_true():
            return {}

    if b and host.flag:

        @router.get("/and-false")
        def and_false():
            return {}

    if host.flag:

        @router.get("/unknown")
        def unknown():
            return {}

    if c:

        @router.get("/c-none")
        def c_none():
            return {}

    if a:

        @router.get("/chain-if")
        def chain_if():
            return {}

    else:

        @router.get("/chain-else")
        def chain_else():
            return {}

    return router


def reassigned(enabled=False):
    router = APIRouter(prefix="/reassigned")
    enabled = True
    if enabled:

        @router.get("/x")
        def reassigned_x():
            return {}

    return router


def make_order():
    router = APIRouter(prefix="/order")

    @router.get("/{name}")
    def order_param(name: str):
        return {"name": name}

    return router
