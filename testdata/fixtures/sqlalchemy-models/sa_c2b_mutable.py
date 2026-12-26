"""SA-C2b: <M>.as_mutable(<type>) is the type it is given."""
from sqlalchemy import JSON, Column, Integer, Text
from sqlalchemy.ext.mutable import Mutable, MutableDict
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Tracked(Mutable, dict):
    @classmethod
    def coerce(cls, key, value):
        return value


class Base(DeclarativeBase):
    pass


class Mutables(Base):
    __tablename__ = "mutables"

    id = Column(Integer, primary_key=True)
    options = Column(MutableDict.as_mutable(JSON), nullable=False)
    tracked: Mapped[dict] = mapped_column(Tracked.as_mutable(Text), index=True)
