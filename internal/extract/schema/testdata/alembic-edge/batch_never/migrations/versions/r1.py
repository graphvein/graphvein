"""recreate="never" renames in place"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    with op.batch_alter_table("p", recreate="never") as batch:
        batch.alter_column("code", new_column_name="kode", existing_type=sa.String(5))


def downgrade():
    pass
