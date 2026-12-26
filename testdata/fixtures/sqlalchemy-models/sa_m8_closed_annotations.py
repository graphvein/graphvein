"""SA-M8 and SA-M10: annotations that carry no mapped_column (NewType,
Literal[...] and dict[...] aliases, a nested class), and types that are no
column name (a parametrised TypeDecorator, a rebound base)."""
import enum
from typing import TYPE_CHECKING, Any, Literal, NewType, Union

from sqlalchemy import JSON, String
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column
from sqlalchemy.types import TypeDecorator as _TypeDecorator

if TYPE_CHECKING:
    TypeDecorator = _TypeDecorator[Any]
else:
    TypeDecorator = _TypeDecorator

Token = NewType("Token", str)
Verdict = Literal["yes", "no"]
Payload = dict[str, Any]


class Short(TypeDecorator):
    impl = String(5)
    cache_ok = True


class Wide(_TypeDecorator[Any]):
    impl = String(50)
    cache_ok = True


class Base(DeclarativeBase):
    pass


class Closed(Base):
    __tablename__ = "closed"

    class Status(enum.Enum):
        open = "open"
        shut = "shut"

    id: Mapped[int] = mapped_column(primary_key=True)
    token: Mapped[Token] = mapped_column(String(64), unique=True)
    verdict: Mapped[Verdict] = mapped_column(String(3))
    payload: Mapped[Payload | None] = mapped_column(JSON)
    status: Mapped[Status] = mapped_column(String(4), index=True)
    short: Mapped[str] = mapped_column(Short())
    wide: Mapped[Union[str, None]] = mapped_column(Wide)
