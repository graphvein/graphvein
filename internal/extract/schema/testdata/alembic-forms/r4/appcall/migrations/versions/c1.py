"""tables

Revision ID: c1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "c1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("q1", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_table("q2", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))


def downgrade():
    pass
