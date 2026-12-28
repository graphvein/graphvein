import os

import requests


def invoices():
    return requests.get(os.environ["BILLING_URL"] + "/invoices")
