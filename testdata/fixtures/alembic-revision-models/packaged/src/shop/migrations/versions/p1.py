"""p1"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.orm import declarative_base

revision = "p1"
down_revision = None

Base = declarative_base()


class OldItem(Base):
    __tablename__ = "items"
    id = sa.Column(sa.Integer, primary_key=True)


def upgrade():
    op.execute(sa.select(OldItem))
