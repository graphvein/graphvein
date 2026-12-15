import os

import requests

BASE = os.environ.get("APP_URL", "http://localhost:8000")

# SI-7: documentation examples call the repository's own server.
requests.get(f"{BASE}/api/stock")
requests.get("http://localhost:8000/health/")
requests.get("https://example.com/api/stock")
