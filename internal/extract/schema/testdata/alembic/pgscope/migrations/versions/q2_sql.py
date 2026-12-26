"""literal SQL scoped to the table it names: statistics, an index rename,
SET NOT NULL, a foreign key with ON DELETE CASCADE, a constraint rename
(AL-O8, AL-C7)

Revision ID: q2
Revises: q1
"""
from alembic import op

revision = "q2"
down_revision = "q1"
branch_labels = None
depends_on = None

TABLE = "h"


def upgrade():
    op.execute("CREATE STATISTICS g_stats (dependencies) ON id, v FROM g")
    op.execute("ALTER INDEX IF EXISTS ix_g_v RENAME TO ix_g_v2")
    op.execute(f"ALTER TABLE {TABLE} ALTER COLUMN w SET NOT NULL")
    op.execute(
        "ALTER TABLE k ADD COLUMN owner_id INTEGER "
        "CONSTRAINT k_owner_id_fkey REFERENCES owner(id) ON DELETE CASCADE"
    )
    op.execute("ALTER TABLE k RENAME CONSTRAINT k_owner_id_fkey TO k_owner_fkey")


def downgrade():
    pass
