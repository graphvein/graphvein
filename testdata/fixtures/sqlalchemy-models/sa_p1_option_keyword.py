"""SA-P1 (F9): a table option that is neither a Table() keyword nor
<dialect>_<argument> (TypeError)."""
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class K(Base):
    __tablename__ = "k"
    __table_args__ = {"engine": "InnoDB"}
    id: Mapped[int] = mapped_column(primary_key=True)
