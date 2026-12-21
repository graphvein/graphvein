"""SA-P1 (F9): a UniqueConstraint naming the attribute, not the column; the
class cannot be created (ConstraintColumnNotFoundError)."""
from sqlalchemy import String, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class K(Base):
    __tablename__ = "k"
    __table_args__ = (UniqueConstraint("name", name="uq_k_name"),)
    id: Mapped[int] = mapped_column("kid", primary_key=True)
    name: Mapped[str] = mapped_column("db_name", String(20))
