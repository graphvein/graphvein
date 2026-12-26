import os

import requests

PEM = """-----BEGIN RSA PRIVATE KEY-----
MIIE{{R:py-pem}}
-----END RSA PRIVATE KEY-----"""
CONFIG = """
[db]
password = {{P:py-multi-line}}
"""


def forms():
    requests.get("https://h.example.net/a?token={t}".format(t="{{P:py-named-format}}"))
    requests.get("https://{}:{}@h.example.net/b".format("svc", "{{P:py-both-formatted}}"))
    requests.get("https://%(u)s:%(p)s@h.example.net/c" % {"u": "svc", "p": "{{P:py-percent-mapping}}"})
    requests.get("https://h.example.net/d?token=" + os.environ.get("ORDERS", "{{P:py-default-argument}}"))
    requests.get("https://h.example.net/e?token=" + str("{{P:py-call}}"))
    requests.get("https://h.example.net/f?" + "token=" + "{{P:py-split-name}}")
    requests.get("https://h.example.net/g?accesstoken={{P:py-accesstoken}}")
