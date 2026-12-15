"""URL join oracle of the Python outbound reader (T119, ADR 0107).

Reads the cases the pycalls test writes and prints, for each, the URL the
real library builds: httpx's Client(base_url=b).build_request("GET", p).url
and CPython's urllib.parse.urljoin(b, p). Never run by CI; run by
scripts/oracle/url_join.sh in a scratch virtual environment.
"""

import json
import sys
from urllib.parse import urljoin

import httpx


def main() -> None:
    with open(sys.argv[1], encoding="utf-8") as f:
        cases = json.load(f)
    out = []
    for c in cases:
        result = {"id": c["id"]}
        try:
            if c["library"] == "httpx":
                url = httpx.Client(base_url=c["base"]).build_request("GET", c["path"]).url
                result["url"] = str(url)
                result["path"] = url.path
            else:
                result["url"] = urljoin(c["base"], c["path"])
        except Exception as e:  # noqa: BLE001 - every failure is a result
            result["error"] = type(e).__name__
        out.append(result)
    json.dump(out, sys.stdout, indent=1)


if __name__ == "__main__":
    main()
