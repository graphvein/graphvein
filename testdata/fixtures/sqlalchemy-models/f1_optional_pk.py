"""F1: an Optional primary key keeps nullable=True in the metadata (SA-C3)."""
from typing import Optional

from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class OptionalKey(Base):
    __tablename__ = "optional_key"

    id: Mapped[Optional[int]] = mapped_column(primary_key=True)
    label: Mapped[str]
