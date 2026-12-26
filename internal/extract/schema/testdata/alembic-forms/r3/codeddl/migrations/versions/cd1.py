"""a function whose body runs DDL, then a data statement (AL-O11, AL-O8)

Revision ID: cd1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "cd1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("codeddl_t", sa.Column("id", sa.Integer(), primary_key=True))
    op.execute(
        """CREATE FUNCTION codeddl_grow() RETURNS void LANGUAGE plpgsql AS $$
        BEGIN
            EXECUTE 'ALTER TABLE codeddl_t ADD COLUMN extra int';
        END;
        $$"""
    )
    op.execute("SELECT codeddl_grow()")
