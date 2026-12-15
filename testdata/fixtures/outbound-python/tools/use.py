import requests

# A local module named requests shadows the library: OB-U.
requests.get("http://catalog:8000/items")
