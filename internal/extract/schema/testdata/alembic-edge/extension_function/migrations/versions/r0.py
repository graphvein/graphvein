"""a function of an extension the revision creates"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("item", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("key", sa.String(40), nullable=True))
    op.create_table("other", sa.Column("id", sa.Integer(), primary_key=True))
    op.execute('CREATE EXTENSION IF NOT EXISTS "uuid-ossp"')
    op.execute("UPDATE item SET key = uuid_generate_v4()")


def downgrade():
    pass
