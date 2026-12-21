"""SA-K1 (F19): a naming convention assigned to the MetaData after it is
made: written constraint and index names are not claimed."""
from sqlalchemy import Index, MetaData, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

meta = MetaData()
meta.naming_convention = {"uq": "uq_%(table_name)s_%(constraint_name)s", "ix": "ix_%(table_name)s_%(constraint_name)s"}


class Base(DeclarativeBase):
    metadata = meta


class I(Base):
    __tablename__ = "i"
    __table_args__ = (UniqueConstraint("a", name="written"), Index("byb", "b"))
    id: Mapped[int] = mapped_column(primary_key=True)
    a: Mapped[int]
    b: Mapped[int]
