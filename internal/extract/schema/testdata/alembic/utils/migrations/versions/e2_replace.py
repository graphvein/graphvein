"""replace and drop entities, then plain operations

Revision ID: e2
Revises: e1
"""
from alembic import op
import sqlalchemy as sa
from alembic_utils.pg_function import PGFunction
from alembic_utils.pg_trigger import PGTrigger
from alembic_utils.pg_view import PGView

revision = "e2"
down_revision = "e1"
branch_labels = None
depends_on = None


def upgrade():
    op.replace_entity(
        PGFunction(
            schema="public",
            signature="item_search_update()",
            definition="RETURNS trigger AS $$\n    BEGIN\n        NEW.search := upper(NEW.name);\n        RETURN NEW;\n    END;\n    $$ LANGUAGE plpgsql",
        )
    )
    op.replace_entity(
        PGView(schema="public", signature="item_names", definition="SELECT id, name, search FROM item")
    )
    item_search_trigger = PGTrigger(
        schema="public",
        signature="item_search_trigger",
        on_entity="public.item",
        is_constraint=False,
        definition="BEFORE INSERT OR UPDATE ON item\n    FOR EACH ROW EXECUTE FUNCTION item_search_update()",
    )
    op.drop_entity(item_search_trigger)
    op.add_column("item", sa.Column("price", sa.Integer(), nullable=True))
    op.create_table(
        "label",
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("item_id", sa.Integer(), sa.ForeignKey("item.id", ondelete="CASCADE"), nullable=False),
    )


def downgrade():
    pass
