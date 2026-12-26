"""s1"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.orm import declarative_base

revision = "s1"
down_revision = None

Base = declarative_base()


class OldTeam(Base):
    __tablename__ = "teams"
    id = sa.Column(sa.Integer, primary_key=True)


def upgrade():
    op.execute(sa.select(OldTeam))
