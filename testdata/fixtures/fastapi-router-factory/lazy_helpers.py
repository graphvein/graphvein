"""T092 Revision 4: ADR 0019 helper calls in positions that may not run.

A helper call inside a lambda, a comprehension, a conditional expression,
an assert or the right operand of and/or counts as a call in a
conditional context: its helper-context paths are conditional (L1 to L6).
The direct call (L0) stays unconditional.
"""

from fastapi import APIRouter, FastAPI

lazy_app = FastAPI()
router = APIRouter()


@router.get("/x")
def handler():
    return {}


def attach_direct(app):
    app.include_router(router, prefix="/lazy/direct")


def attach_lambda(app):
    app.include_router(router, prefix="/lazy/lambda")


def attach_and(app):
    app.include_router(router, prefix="/lazy/and")


def attach_or(app):
    app.include_router(router, prefix="/lazy/or")


def attach_comprehension(app):
    app.include_router(router, prefix="/lazy/comprehension")


def attach_ternary_yes(app):
    app.include_router(router, prefix="/lazy/ternary-yes")


def attach_ternary_no(app):
    app.include_router(router, prefix="/lazy/ternary-no")


def attach_assert(app):
    app.include_router(router, prefix="/lazy/assert")


# L0: a direct call.
attach_direct(lazy_app)
# L1: a lambda nobody calls.
later = lambda: attach_lambda(lazy_app)  # noqa: E731
# L2: the right operand of and (runs: the left operand is true).
ready = True
ready and attach_and(lazy_app)
# L3: the right operand of or (does not run).
ready or attach_or(lazy_app)
# L4: a comprehension over an empty list.
[attach_comprehension(lazy_app) for _ in []]
# L5: a conditional expression: the taken and the other branch.
attach_ternary_yes(lazy_app) if ready else attach_ternary_no(lazy_app)
# L6: an assert (python -O skips it; here it runs, returns None and
# fails: caught).
try:
    assert attach_assert(lazy_app)
except AssertionError:
    pass
