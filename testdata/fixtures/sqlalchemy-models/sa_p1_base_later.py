"""SA-P1 (F17): a mixin base defined after the class."""
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class X(LaterMixin, Base):
    __tablename__ = "x"
    id: Mapped[int] = mapped_column(primary_key=True)


class LaterMixin:
    extra: Mapped[int] = mapped_column(default=0)
