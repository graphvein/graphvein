#!/usr/bin/env bash
# Runs publish.sh with stand-ins, no docker run.
set -e
bash scripts/publish.sh --dry-run | grep -q ready
