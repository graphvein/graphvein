"""SA-M5: mixin and __abstract__ columns are copied to each mapped subclass."""
import datetime

from sqlalchemy import ForeignKey, Integer, String
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Timestamps:
    created: Mapped[datetime.datetime]
    note = mapped_column(String(20), nullable=True)


class OwnedMixin:
    owner_id: Mapped[int] = mapped_column(ForeignKey("owner.id"))


class IDModel(Base):
    __abstract__ = True
    id: Mapped[int] = mapped_column(Integer, primary_key=True)


class Owner(IDModel):
    __tablename__ = "owner"


class Item(Timestamps, OwnedMixin, IDModel):
    __tablename__ = "item"
    name: Mapped[str] = mapped_column(String(50))


class Tag(Timestamps, OwnedMixin, IDModel):
    __tablename__ = "tag"
