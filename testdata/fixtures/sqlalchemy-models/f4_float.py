"""F4: Mapped[float] is Float in 2.0 and Double in 2.1 (SA-C1, per major)."""
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Measure(Base):
    __tablename__ = "measure"

    id: Mapped[int] = mapped_column(primary_key=True)
    value: Mapped[float]
