"""SA-M8: annotation aliases, and Annotated[T, mapped_column(...)] in Mapped[...]."""
from typing import Annotated, Optional

from sqlalchemy import BigInteger, ForeignKey, String
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column
from typing_extensions import TypeAlias

from sa_m8_shared import Code, Handle

IntPK = Annotated[int, mapped_column(BigInteger, primary_key=True)]
Title = Annotated[str, mapped_column(String(50), index=True)]
Loose = Annotated[str, mapped_column(String(30), nullable=True)]
Strict = Annotated[Optional[str], mapped_column(nullable=False)]
MaybeText = Optional[str]
UserId: TypeAlias = int
Named = Annotated[str, mapped_column("ignored", String(3))]
OwnerRef = Annotated[int, mapped_column(ForeignKey("owner.id", ondelete="CASCADE"))]
Uniq = Annotated[str, mapped_column(unique=True, default="a", server_default="b")]


class Base(DeclarativeBase):
    pass


class Owner(Base):
    __tablename__ = "owner"

    id: Mapped[IntPK]


class Aliased(Base):
    __tablename__ = "aliased"

    id: Mapped[IntPK] = mapped_column()
    title: Mapped[Title]
    subtitle: Mapped[Optional[Title]]
    caption: Mapped[Title | None] = mapped_column(index=False)
    heading: Mapped[Title] = mapped_column("head", String(80))
    loose: Mapped[Loose]
    tight: Mapped[Loose] = mapped_column(nullable=False)
    strict: Mapped[Strict]
    maybe: Mapped[MaybeText]
    user_id: Mapped[UserId]
    named: Mapped[Named]
    owner_id: Mapped[OwnerRef]
    uniq: Mapped[Uniq]
    uniq_off: Mapped[Uniq] = mapped_column(unique=False, default="c", server_default="d")
    inline: Mapped[Annotated[str, mapped_column(String(7))]]
    code: Mapped[Code]
    handle: Mapped[Handle]
