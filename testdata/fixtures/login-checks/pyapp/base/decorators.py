"""A class decorator that lets FastAPI build the class of a route."""

import inspect
from typing import get_type_hints

from fastapi import APIRouter, Depends


def controller(router: APIRouter):
    def decorate(cls):
        prepare(cls)
        members = [f for _, f in inspect.getmembers(cls, inspect.isfunction)]
        for route in router.routes:
            if route.endpoint in members:
                bind(cls, route.endpoint)
        routes = list(router.routes)
        router.routes.clear()
        for route in routes:
            router.add_api_route(route.path.removeprefix(router.prefix), route.endpoint, methods=list(route.methods))
        return cls

    return decorate


def prepare(cls):
    names = [n for n in get_type_hints(cls) if not n.startswith("_")]

    def init(self, **values):
        for name in names:
            setattr(self, name, values[name])

    cls.__init__ = init
    cls.__signature__ = inspect.Signature(
        [inspect.Parameter(n, inspect.Parameter.KEYWORD_ONLY, default=getattr(cls, n), annotation=object) for n in names]
    )


def bind(cls, endpoint):
    first, *rest = inspect.signature(endpoint).parameters.values()
    first = first.replace(default=Depends(cls))
    rest = [p.replace(kind=inspect.Parameter.KEYWORD_ONLY) for p in rest]
    endpoint.__signature__ = inspect.Signature([first, *rest])


def tagged(router: APIRouter):
    def decorate(cls):
        cls.router = router
        return cls

    return decorate
