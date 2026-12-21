"""SA-X1: __table_args__ constraints and indexes."""
from sqlalchemy import CheckConstraint, ForeignKeyConstraint, Index, PrimaryKeyConstraint, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Region(Base):
    __tablename__ = "region"

    country: Mapped[str]
    code: Mapped[str]

    __table_args__ = (PrimaryKeyConstraint("country", "code"),)


class Store(Base):
    __tablename__ = "store"

    id: Mapped[int] = mapped_column(primary_key=True)
    country: Mapped[str]
    code: Mapped[str]
    name: Mapped[str]
    rank: Mapped[int]

    __table_args__ = (
        ForeignKeyConstraint(["country", "code"], ["region.country", "region.code"], ondelete="CASCADE"),
        UniqueConstraint("name", name="store_name_key"),
        Index("store_rank_idx", "rank"),
        Index("store_country_name", "country", "name", unique=True),
        CheckConstraint("rank >= 0", name="store_rank_check"),
        {"comment": "stores"},
    )
