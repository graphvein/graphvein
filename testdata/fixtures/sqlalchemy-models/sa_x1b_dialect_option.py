"""SA-X1b: a dialect-prefixed table option (postgresql_with). SQLAlchemy
2.1 accepts it and the claimed facts are the same as without it; 2.0
rejects it at class creation (ArgumentError), so the oracle compares it
for 2.1 only."""
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Stored(Base):
    __tablename__ = "stored"

    id: Mapped[int] = mapped_column(primary_key=True)
    label: Mapped[str]

    __table_args__ = ({"postgresql_with": {"fillfactor": 70}},)
