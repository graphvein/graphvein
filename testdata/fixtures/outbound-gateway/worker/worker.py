"""The worker calls catalog through nginx (row SI-G1)."""
import os

import requests


def fetch_item():
    return requests.get(os.environ["EDGE_URL"] + "/api/catalog/items/5")
