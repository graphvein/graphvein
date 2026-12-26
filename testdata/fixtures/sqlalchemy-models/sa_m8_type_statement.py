"""SA-M8: PEP 695 type statements (read from SQLAlchemy 2.0.44)."""
from typing import Annotated

from sqlalchemy import String
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

type Word = str
type MaybeWord = str | None
type Short = Annotated[str, mapped_column(String(7), index=True)]


class Base(DeclarativeBase):
    pass


class Typed(Base):
    __tablename__ = "typed"

    id: Mapped[int] = mapped_column(primary_key=True)
    word: Mapped[Word]
    maybe: Mapped[MaybeWord]
    short: Mapped[Short]
    short_none: Mapped[Short | None] = mapped_column(String(9))
