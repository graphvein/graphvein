"""SA-P1 (F9): an options dict that is not the last element of
__table_args__ reaches Table() as a schema item (ArgumentError)."""
from sqlalchemy import UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class K(Base):
    __tablename__ = "k"
    __table_args__ = ({"comment": "first"}, UniqueConstraint("code"))
    id: Mapped[int] = mapped_column(primary_key=True)
    code: Mapped[str]
