"""the tables the later revisions scope their reasons to

Revision ID: sc1
Revises:
"""
from alembic import op
import sqlalchemy as sa

revision = "sc1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("a", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("x", sa.Integer(), nullable=True))
    op.create_table("b", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("y", sa.Integer(), nullable=True))
    op.create_table("c", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("z", sa.Integer(), nullable=True))
    op.create_table("d", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("e", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("f", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("g", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("z", sa.Integer(), nullable=True))
    op.create_index("ix_c_z", "c", ["z"])


def downgrade():
    pass
