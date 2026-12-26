"""s2"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.orm import declarative_base

revision = "s2"
down_revision = None

Base = declarative_base()


class KeptOutside(Base):
    __tablename__ = "outside"
    id = sa.Column(sa.Integer, primary_key=True)


def upgrade():
    op.execute(sa.select(KeptOutside))
