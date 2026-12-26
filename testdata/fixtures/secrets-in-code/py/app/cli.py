import argparse

import click
import requests

parser = argparse.ArgumentParser(description="calls https://svc:{{P:argparse-description}}@h.example.net")
parser.add_argument("--password", default="{{P:argparse-default}}", help="like https://svc:{{P:argparse-help}}@h.example.net")


@click.command()
@click.option("--token", default="{{P:click-default}}", help="the token")
@click.option("--url", default="https://svc:{{P:click-url}}@h.example.net/?token={{P:click-url-query}}")
def main(token, url):
    """Pushes to https://svc:{{P:click-description}}@h.example.net."""
    requests.post("https://svc:{{P:click-call}}@api.example.net/api/items")


if __name__ == "__main__":
    main()
