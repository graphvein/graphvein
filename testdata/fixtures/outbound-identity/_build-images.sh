#!/bin/sh
# Builds the images the Kubernetes manifests run (synthetic).
set -e
cd inventory/
docker build -t shopco/inventory:1.4 .
cd ..
docker buildx build --platform linux/amd64 --push -t registry.example.internal:5000/shopco/billing billing
docker build -t "shopco/legacy:$TAG" legacy
docker build --frobnicate -t shopco/legacy:2 legacy
docker build -t shopco/toolbox .
