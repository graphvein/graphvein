"""SC-1: Core Table(...) on a MetaData binding and on Base.metadata."""
from sqlalchemy import Column, ForeignKey, Integer, MetaData, String, Table, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

metadata = MetaData()

followers = Table(
    "followers",
    metadata,
    Column("follower_id", Integer, ForeignKey("person.id"), primary_key=True),
    Column("followed_id", Integer, ForeignKey("person.id"), primary_key=True),
)

person = Table(
    "person",
    metadata,
    Column("id", Integer, primary_key=True),
    Column("handle", String(30), nullable=False),
    UniqueConstraint("handle"),
)


class Base(DeclarativeBase):
    pass


class Group(Base):
    __tablename__ = "grp"
    id: Mapped[int] = mapped_column(primary_key=True)


membership = Table(
    "membership",
    Base.metadata,
    Column("group_id", ForeignKey("grp.id"), primary_key=True),
    Column("note", String),
)
