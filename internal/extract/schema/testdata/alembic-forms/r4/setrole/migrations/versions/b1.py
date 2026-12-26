"""tables

Revision ID: b1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "b1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("p1", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_table("p2", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_index("ix_p1_c", "p1", ["c"])


def downgrade():
    pass
