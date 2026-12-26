"""literal SQL that changes no claimed record (AL-O11)

Revision ID: s1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "s1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table(
        "account",
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("email", sa.String(80), nullable=False),
        sa.Column("search", sa.Text(), nullable=True),
    )
    op.execute("CREATE SEQUENCE account_number_seq START 100")
    op.execute(
        """CREATE OR REPLACE FUNCTION account_search_update() RETURNS trigger
        LANGUAGE plpgsql AS $$
        BEGIN
            NEW.search := lower(NEW.email);
            RETURN NEW;
        END;
        $$"""
    )
    op.execute(
        "CREATE TRIGGER account_search_trigger BEFORE INSERT OR UPDATE ON account "
        "FOR EACH ROW EXECUTE FUNCTION account_search_update()"
    )
    op.execute("ALTER TABLE account SET (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.01)")
    op.execute("ALTER TABLE account RESET (fillfactor)")
    op.execute("COMMENT ON TABLE account IS 'accounts'")
    op.execute("GRANT SELECT ON account TO PUBLIC; REVOKE SELECT ON account FROM PUBLIC")
    op.execute("CREATE PROCEDURE account_touch() LANGUAGE sql AS $$ UPDATE account SET email = email $$")
    op.execute("INSERT INTO account (id, email) VALUES (1, 'a@example.com')")
    op.add_column(
        "account",
        sa.Column("number", sa.BigInteger(), server_default=sa.text("nextval('account_number_seq')"), nullable=False),
    )


def downgrade():
    pass
