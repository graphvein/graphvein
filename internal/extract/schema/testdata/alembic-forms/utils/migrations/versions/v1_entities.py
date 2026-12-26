"""alembic_utils forms the oracle does not run

Revision ID: v1
Revises:
"""
from alembic import op
import sqlalchemy as sa
from alembic_utils.pg_extension import PGExtension
from alembic_utils.pg_function import PGFunction
from alembic_utils.pg_grant_table import PGGrantTable
from alembic_utils.pg_materialized_view import PGMaterializedView

revision = "v1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("report", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_table("total", sa.Column("id", sa.Integer(), primary_key=True))
    op.create_entity(PGGrantTable(schema="public", table="report", role="reader", grant="SELECT", columns=["id"]))
    op.create_entity(PGMaterializedView(schema="public", signature="total", definition="SELECT 1 AS id"))
    op.create_entity(
        PGFunction(
            schema="public",
            signature="two()",
            definition="RETURNS int AS $$ SELECT 2 $$ LANGUAGE sql; ALTER TABLE report ADD COLUMN extra int",
        )
    )
