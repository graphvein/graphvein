#!/bin/sh
# Builds the docs worker image (row KS-20): production evidence for
# docs/worker (row DS-P).
docker build -t example/docs-worker docs/worker
