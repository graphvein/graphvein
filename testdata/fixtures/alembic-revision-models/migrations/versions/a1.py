"""copy emails"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.orm import DeclarativeBase, Mapped, Session, mapped_column

revision = "a1"
down_revision = None


class Base(DeclarativeBase):
    pass


class OldUser(Base):
    __tablename__ = "users"
    id: Mapped[int] = mapped_column(primary_key=True)
    mail: Mapped[str]


old_links = sa.Table("old_links", Base.metadata, sa.Column("id", sa.Integer, primary_key=True))


def upgrade():
    session = Session(op.get_bind())
    session.query(OldUser).all()
