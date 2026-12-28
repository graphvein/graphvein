"""Routes that are methods of a class, and a router with its own class."""

from fastapi import APIRouter, Depends

from .auth import current_user, needs, session_user
from .base import UserView, VisitorView, controller, tagged


class UserRouter(APIRouter):
    def __init__(self, prefix: str = "", **kwargs):
        super().__init__(prefix=prefix, dependencies=[Depends(current_user)], **kwargs)


user_router = APIRouter(prefix="/seen/class")
other_router = APIRouter(prefix="/unknown/other")
public_router = APIRouter(prefix="/unknown/class")
staff_router = UserRouter(prefix="/seen/subclass")


@controller(user_router)
class Orders(UserView):
    @user_router.get("/orders")
    def orders(self):
        return self.cache


@controller(public_router)
class Offers(VisitorView):
    """The subclass replaces the user of its base: visitors get through."""

    @public_router.get("/offers")
    def offers(self):
        return self.cache


@tagged(public_router)
class Notes(UserView):
    """The decorator builds nothing: the attributes are no dependencies."""

    @public_router.get("/notes")
    def notes(self):
        return []


@controller(user_router)
class Reports(UserView):
    """The class belongs to another router than its method."""

    @public_router.get("/reports")
    def reports(self):
        return []


@staff_router.get("/staff")
def staff():
    return []


@user_router.get("/session")
def session(user=Depends(session_user)):
    return []


@user_router.get("/needs", dependencies=[needs("editor")])
def with_needs():
    return []
