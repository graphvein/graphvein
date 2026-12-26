"""tables

Revision ID: a1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "a1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t1", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_table("t2", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_table("t3", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_table("t4", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_table("t5", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))
    op.create_table("t6", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("c", sa.Integer(), nullable=True))


def downgrade():
    pass
