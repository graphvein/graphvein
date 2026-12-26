from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = "r0"
branch_labels = None
depends_on = None


def upgrade():
    op.add_column("account", sa.Column("email", sa.String(120)))


def downgrade():
    pass
