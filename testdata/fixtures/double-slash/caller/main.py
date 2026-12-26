import urllib.request

import requests

BILLING = "http://billing:8080/"
USERS = "http://users:8080/"


def charge():
    requests.post(BILLING + "/charge")


def user():
    requests.get(f"{USERS}/users/7")


def refund():
    requests.post("http://billing:8080/api//refunds")


def plans():
    requests.get("http://billing:8080//acme/plans")


def nothing():
    requests.get("http://billing:8080//nothing")


def stock():
    requests.get("http://stock:8080//stock")


def dots():
    urllib.request.urlopen("http://billing:8080//api/../charge", data=b"")
