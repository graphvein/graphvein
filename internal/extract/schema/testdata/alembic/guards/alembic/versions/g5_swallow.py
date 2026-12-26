"""a try whose handler only logs (AL-A2)

Revision ID: g5
Revises: g4
"""
from alembic import op
import sqlalchemy as sa

revision = "g5"
down_revision = "g4"
branch_labels = None
depends_on = None


def upgrade():
    try:
        op.add_column("tag", sa.Column("weight", sa.Integer(), nullable=True))
        op.create_index("ix_tag_weight", "tag", ["weight"])
    except Exception as e:
        print(e)
