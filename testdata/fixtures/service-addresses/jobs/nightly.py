import os

import requests

LEDGER = os.getenv("LEDGER_URL", "http://ledger.money:7000")


def close_day():
    requests.post(LEDGER + "/entries")
    requests.get("http://billing:8080/admin/report")
    requests.get("http://mail:8025/outbox")
    # Another port is another address.
    requests.get("http://billing:9090/invoices/1")
    # localhost is this machine.
    requests.get("http://localhost:8080/invoices/1")
    # The bare address: row LF-1 links it to no route.
    requests.get("http://billing:8080/")
