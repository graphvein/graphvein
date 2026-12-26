"""a column default that runs a function whose body runs DDL (AL-O11)

Revision ID: rd1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "rd1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("rundefault_t", sa.Column("id", sa.Integer(), primary_key=True))
    op.execute(
        """CREATE FUNCTION rundefault_next() RETURNS int LANGUAGE plpgsql AS $$
        BEGIN
            EXECUTE 'DROP TABLE rundefault_t';
            RETURN 1;
        END;
        $$"""
    )
    op.add_column("rundefault_t", sa.Column("n", sa.Integer(), server_default=sa.text("rundefault_next()"), nullable=True))
