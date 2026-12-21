#!/bin/sh
# Starts `next dev`, which keeps its own .next build cache; a production
# build never runs here, so the variable it sets is no build override.
NEXT_PUBLIC_API_HOST=/ npm run dev
