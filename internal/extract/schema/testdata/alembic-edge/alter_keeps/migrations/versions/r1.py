"""constraint actions (Postgres)"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.execute("ALTER TABLE owner ADD CONSTRAINT n_check CHECK (n IS NOT NULL) NOT VALID, ALTER COLUMN extra SET DEFAULT 1")
    op.execute("ALTER TABLE owner VALIDATE CONSTRAINT n_check")
    op.execute("ALTER TABLE owner DROP CONSTRAINT n_check")


def downgrade():
    pass
