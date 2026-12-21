#!/bin/sh
# Builds and pushes the images (synthetic).
set -e
cd search
docker build -t shopco/search:latest .
docker push shopco/search:latest
cd ..
