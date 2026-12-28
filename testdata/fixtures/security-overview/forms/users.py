"""Forms of names and defaults."""
import os

# Trap: the key of the map is the token, so no name is shown.
USERS = {"planted-secret-token": "planted-user-1"}
os.environ.setdefault("QUEUE_PASSWORD", "planted-python-3")
