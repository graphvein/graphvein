"""The classes that class-based routes extend."""

from fastapi import Depends, Header

from ..auth import current_user, database, maybe_user

LANGUAGES = {"en": 1}


def language(accept_language: str | None = Header(None)):
    return LANGUAGES.get(accept_language or "en")


class BaseView:
    db: object = Depends(database)
    _cache: dict | None = None

    @property
    def cache(self):
        return self._cache or {}


class UserView(BaseView):
    user: dict = Depends(current_user)


class VisitorView(UserView):
    user: dict | None = Depends(maybe_user)
