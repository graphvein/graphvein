from alembic import op
import sqlalchemy as sa

revision = "f2"
down_revision = "f1"
branch_labels = None
depends_on = None


def upgrade():
    op.add_column("users", sa.Column("email", sa.String(320)))
    op.create_unique_constraint("users_email_key", "users", ["email"])


def downgrade():
    op.drop_constraint("users_email_key", "users")
    op.drop_column("users", "email")
