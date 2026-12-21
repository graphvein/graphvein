"""T1b: postgresql dialect types (create_all fails on sqlite: no rendering)."""
from sqlalchemy import ARRAY, Integer, String
from sqlalchemy.dialects import postgresql
from sqlalchemy.dialects.postgresql import JSONB, TSVECTOR
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class PgOnly(Base):
    __tablename__ = "pg_only"

    id: Mapped[int] = mapped_column(primary_key=True)
    doc: Mapped[dict] = mapped_column(JSONB)
    search = mapped_column(TSVECTOR, nullable=True)
    ids: Mapped[list[int]] = mapped_column(ARRAY(Integer))
    names: Mapped[list[str]] = mapped_column(ARRAY(String))
    pg_ids = mapped_column(postgresql.ARRAY(Integer), nullable=False)
