"""alembic_utils entities (Postgres only)

Revision ID: e1
Revises:
"""
from alembic import op
import sqlalchemy as sa
from alembic_utils.pg_extension import PGExtension
from alembic_utils.pg_function import PGFunction
from alembic_utils.pg_materialized_view import PGMaterializedView
from alembic_utils.pg_policy import PGPolicy
from alembic_utils.pg_trigger import PGTrigger
from alembic_utils.pg_view import PGView

revision = "e1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    public_citext = PGExtension(schema="public", signature="citext")
    op.create_entity(public_citext)
    op.create_table(
        "item",
        sa.Column("id", sa.Integer(), nullable=False),
        sa.Column("name", sa.String(40), nullable=False),
        sa.Column("search", sa.Text(), nullable=True),
        sa.PrimaryKeyConstraint("id", name=op.f("item_pkey")),
    )
    op.create_index("ix_item_name", "item", ["name"])
    item_search_update = PGFunction(
        schema="public",
        signature="item_search_update()",
        definition="RETURNS trigger AS $$\n    BEGIN\n        NEW.search := lower(NEW.name);\n        RETURN NEW;\n    END;\n    $$ LANGUAGE plpgsql",
    )
    op.create_entity(item_search_update)
    item_search_trigger = PGTrigger(
        schema="public",
        signature="item_search_trigger",
        on_entity="public.item",
        is_constraint=False,
        definition="BEFORE INSERT OR UPDATE ON item\n    FOR EACH ROW EXECUTE FUNCTION item_search_update()",
    )
    op.create_entity(item_search_trigger)
    op.create_entity(
        PGView(schema="public", signature="item_names", definition="SELECT id, name FROM item")
    )
    item_counts = PGMaterializedView(
        schema="public",
        signature="item_counts",
        definition="SELECT name, count(*) AS n FROM item GROUP BY name",
        with_data=True,
    )
    op.create_entity(item_counts)
    item_policy = PGPolicy(
        schema="public",
        signature="item_read",
        on_entity="public.item",
        definition="AS PERMISSIVE FOR SELECT TO public USING (true)",
    )
    op.create_entity(item_policy)


def downgrade():
    pass
