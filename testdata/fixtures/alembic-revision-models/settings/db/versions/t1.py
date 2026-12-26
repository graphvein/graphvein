"""t1"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.orm import declarative_base

revision = "t1"
down_revision = None

Base = declarative_base()


class OldNote(Base):
    __tablename__ = "notes"
    id = sa.Column(sa.Integer, primary_key=True)


def upgrade():
    op.execute(sa.select(OldNote))
