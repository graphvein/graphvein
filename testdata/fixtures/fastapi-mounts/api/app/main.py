import os

import uvicorn
from fastapi import APIRouter, FastAPI, routing
from starlette.routing import Mount
from starlette.staticfiles import StaticFiles

from . import local, spa

app = FastAPI()


@app.get("/health")
def health():
    return {}


# M1: app.mount with a constant prefix. The sub-app answers only below the
# mount: /sub/sub/ping, never /sub/ping.
sub = FastAPI()


@sub.get("/sub/ping")
def sub_ping():
    return {}


app.mount("/sub", sub)

# M2: a mount with a prefix read from the environment: no path, the hop
# is stored in unresolved_mounts. (On an app of its own: a mount whose
# prefix is not read may take any later route of the app it is on, M19.)
env = FastAPI()


@env.get("/env/ping")
def env_ping():
    return {}


env_host = FastAPI()
env_host.mount(os.environ["SUB"], env)

# M3: include_router inside the mounted sub-app.
inner = FastAPI()
items = APIRouter(prefix="/r")


@items.get("/x")
def inner_x():
    return {}


inner.include_router(items, prefix="/inc")
app.mount("/m", inner)

# M4: nested mounts.
mid = FastAPI()
leaf = FastAPI()


@leaf.get("/leaf")
def leaf_route():
    return {}


mid.mount("/b", leaf)
app.mount("/a", mid)

# M5: a conditional mount.
admin = FastAPI()


@admin.get("/panel")
def admin_panel():
    return {}


if os.environ.get("ADMIN"):
    app.mount("/admin", admin)

# M6: Starlette Mount in the routes list of a FastAPI app: composed as
# app.mount would be, /lst/listed only.
listed = FastAPI()


@listed.get("/listed")
def listed_route():
    return {}


outer = FastAPI(routes=[Mount("/lst", app=listed)])

# M7: Mount through fastapi.routing, positional app argument: /lst2/listed2.
listed2 = FastAPI()


@listed2.get("/listed2")
def listed2_route():
    return {}


outer2 = FastAPI(routes=[routing.Mount("/lst2", listed2)])

# M8: app.router.mount is app.mount: /raw/raw only.
raw = FastAPI()


@raw.get("/raw")
def raw_route():
    return {}


app.router.mount("/raw", raw)

# M9: Mount of something that is not a FastAPI app, and a project class
# named Mount: neither consumes an app.
static = Mount("/static", app=StaticFiles(directory="static"))
kept = FastAPI()


@kept.get("/kept")
def kept_route():
    return {}


holder = local.Mount("/kept", kept)

# M10: an app only a test mounts keeps its own root.
standalone = FastAPI()


@standalone.get("/alone")
def alone():
    return {}


# M11: a routes-list Mount whose prefix is not a constant: no path, the hop
# is stored in unresolved_mounts.
listed_env = FastAPI()


@listed_env.get("/listed-env")
def listed_env_route():
    return {}


outer3 = FastAPI(routes=[Mount(os.environ["LST"], app=listed_env)])

# M12: a Mount in an APIRouter's routes list, the router included in an app:
# not composed (FastAPI's include_router copies no Mount), no path.
in_router = FastAPI()


@in_router.get("/in-router")
def in_router_route():
    return {}


mount_router = APIRouter(routes=[Mount("/mr", app=in_router)])
outer4 = FastAPI()
outer4.include_router(mount_router)

# M13: a routes list bound to a name first: not read, no path.
by_name = FastAPI()


@by_name.get("/by-name")
def by_name_route():
    return {}


named_routes = [Mount("/nm", app=by_name)]
outer5 = FastAPI(routes=named_routes)

# M14: x.router.mount with a prefix that is not a constant: the hop.
raw_env = FastAPI()


@raw_env.get("/raw-env")
def raw_env_route():
    return {}


raw_host = FastAPI()
raw_host.router.mount(os.environ["RAW"], raw_env)


# M15: a mount on an APIRouter the app includes. FastAPI serves it only
# from 0.137.0, and this project's manifest proves no version: no path.
router_mounted = FastAPI()


@router_mounted.get("/rs")
def router_mounted_route():
    return {}


mounting_router = APIRouter(prefix="/rp")
mounting_router.mount("/rm", router_mounted)
app.include_router(mounting_router, prefix="/ri")

# M16: a route added after a mount at its prefix is never reached (the
# mounted app answers, 404 included); one added before it, the prefix
# itself and a parameter segment below a literal prefix are.
@app.get("/sh/early")
def shadow_early():
    return {}


inc_before = APIRouter()


@inc_before.get("/sh/inc-before")
def shadow_inc_before():
    return {}


app.include_router(inc_before)
shadow_sub = FastAPI()


@shadow_sub.get("/a")
def shadow_sub_a():
    return {}


app.mount("/sh", shadow_sub)


@app.get("/sh/a")
def shadow_late_a():
    return {}


@app.get("/sh")
def shadow_prefix():
    return {}


@app.get("/sh/")
def shadow_prefix_slash():
    return {}


@app.get("/{v}/c")
def shadow_param():
    return {}


# M17: a route included after the mount is taken too.
inc_after = APIRouter()


@inc_after.get("/sh/inc-after")
def shadow_inc_after():
    return {}


app.include_router(inc_after)

# M18: a mount of something that is not a FastAPI app takes its prefix
# all the same.
files_app = FastAPI()
files_app.mount("/files", StaticFiles(directory="static"))


@files_app.get("/files/list")
def files_list():
    return {}


@files_app.get("/listing")
def files_listing():
    return {}


# M19: a mount whose prefix is not read may take any later path; an
# earlier route keeps its path.
dyn_app = FastAPI()


@dyn_app.get("/dyn/early")
def dyn_early():
    return {}


dyn_app.mount(os.environ["DYN"], FastAPI())


@dyn_app.get("/dyn/late")
def dyn_late():
    return {}


# M20: an app mounted and also served on its own by uvicorn.run under the
# main guard: its own-root path is kept, conditional.
served_sub = FastAPI()


@served_sub.get("/own")
def served_own():
    return {}


app.mount("/srv", served_sub)

# M21: an app mounted here and served only by a test's uvicorn.run: no
# own-root path (a test does not serve a production app).
served_by_test = FastAPI()


@served_by_test.get("/by-test")
def served_by_test_route():
    return {}


app.mount("/sbt", served_by_test)

# M22: routers included, then a helper of another file mounts the page at
# "/" (the usual layout of an API that serves its built frontend): every
# route is added before the mount and keeps its path.
page_app = FastAPI()
page_router = APIRouter(prefix="/page-api")


@page_router.get("/about")
def page_about():
    return {}


def add_page_routes():
    page_app.include_router(page_router)
    if os.environ.get("PAGE"):
        spa.mount_page(page_app)


add_page_routes()

# M23: the helper is called before the include: the mount answers first.
early_page_app = FastAPI()
early_page_router = APIRouter(prefix="/early-page-api")


@early_page_router.get("/about")
def early_page_about():
    return {}


spa.mount_page(early_page_app)
early_page_app.include_router(early_page_router)

# M24: a helper registers a route, the mount follows its call.
helper_page_app = FastAPI()
spa.register(helper_page_app)
helper_page_app.mount("/", StaticFiles(directory="static"))

# M25: the mount is made in a function without the app as a parameter: the
# order of the mount and the route is not read.
unordered_app = FastAPI()


@unordered_app.get("/unordered")
def unordered():
    return {}


def mount_unordered():
    unordered_app.mount("/", StaticFiles(directory="static"))


mount_unordered()

# M26: a helper that calls a helper mounts the page: a route added after the
# outer call is taken, one added before it is not.
deep_app = FastAPI()


@deep_app.get("/deep-early")
def deep_early():
    return {}


spa.nested(deep_app)


@deep_app.get("/deep-late")
def deep_late():
    return {}


# M27: one helper calls the mounting helper, then adds a route.
both_app = FastAPI()
spa.both(both_app)

# M28: an earlier mount under a condition may not be made: the path is kept.
maybe_app = FastAPI()
if os.environ.get("PAGE"):
    maybe_app.mount("/", StaticFiles(directory="static"))


@maybe_app.get("/maybe")
def maybe():
    return {}


# M29: the same through a helper called under a condition.
maybe_helper_app = FastAPI()
if os.environ.get("PAGE"):
    spa.mount_page(maybe_helper_app)


@maybe_helper_app.get("/maybe-helper")
def maybe_helper():
    return {}


# M30: the mounting helper may return first; a route it adds after the mount is
# taken, one added after the call is kept.
early_exit_app = FastAPI()
spa.mount_if_there(early_exit_app)


@early_exit_app.get("/after-exit")
def after_exit():
    return {}


# M31: a mount in a try body may fail (StaticFiles raises for a missing folder).
tried_app = FastAPI()
try:
    tried_app.mount("/", StaticFiles(directory="missing"))
except RuntimeError:
    pass


@tried_app.get("/after-try")
def after_try():
    return {}


if __name__ == "__main__":
    uvicorn.run(served_sub, host="127.0.0.1", port=8000)
