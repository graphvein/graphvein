"""t2"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.orm import declarative_base

revision = "t2"
down_revision = None

Base = declarative_base()


class OldTag(Base):
    __tablename__ = "tags"
    id = sa.Column(sa.Integer, primary_key=True)


def upgrade():
    op.execute(sa.select(OldTag))
