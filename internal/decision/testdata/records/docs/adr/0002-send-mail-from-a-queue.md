# 2. Send mail from a queue

Date: 2025-03-01

## Status

Accepted

Superseded by [4. Send mail through a provider](0004-send-mail-through-a-provider.md)

## Decision

The worker in `services/mail/worker.go` sends it, `POST /api/mail` adds to it.
