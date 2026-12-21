#!/bin/sh
# Builds the orders image from the repository root (synthetic).
set -e
docker build -f orders/Dockerfile -t shopco/orders .
