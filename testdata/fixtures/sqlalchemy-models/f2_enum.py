"""F2: enum columns (SA-C4): annotation, Enum(<class>), Enum of literal labels."""
import enum

from sqlalchemy import Enum
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Color(enum.Enum):
    red = "r"
    blue = "bb"


class Size(enum.Enum):
    small = 1
    extra_large = 2


class Paint(Base):
    __tablename__ = "paint"

    id: Mapped[int] = mapped_column(primary_key=True)
    color: Mapped[Color]
    size: Mapped[Size] = mapped_column(Enum(Size))
    finish: Mapped[str] = mapped_column(Enum("matte", "gloss", name="finish_kind"))
