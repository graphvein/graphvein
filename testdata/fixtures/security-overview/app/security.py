"""Shows password="planted-doc-1" in a text."""
import os

# Trap: a hash that is compared to spend the same time.
DUMMY_HASH = "$argon2id$v=19$m=65536,t=3,p=4$planted$hash"
ADMIN_PASSWORD_HASH = "$2b$12$plantedhashplantedhash"
SECRET_KEY: str = "planted-python-1"
token = os.getenv("API_TOKEN", "planted-python-2")
database = "postgresql://app:" + os.environ["DB_PASSWORD"] + "@db/app"
password = f"{token}-planted"
PRIVATE = "planted-private-1"
