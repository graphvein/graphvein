"""a cascaded drop and an unimplemented replace

Revision ID: v2
Revises: v1
"""
from alembic import op
from alembic_utils.pg_extension import PGExtension
from alembic_utils.pg_function import PGFunction

revision = "v2"
down_revision = "v1"
branch_labels = None
depends_on = None


def upgrade():
    op.drop_entity(PGFunction(schema="public", signature="one()", definition="RETURNS int AS $$ SELECT 1 $$ LANGUAGE sql"), cascade=True)
    op.replace_entity(PGExtension(schema="public", signature="citext"))
