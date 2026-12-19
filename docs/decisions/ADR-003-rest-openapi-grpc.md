# ADR-003: API Protocols

- Status: Accepted
- Date: 2026-11-20

## Decision

Use REST/JSON for browser and external control-plane APIs, publish an OpenAPI contract, use Server-Sent Events for initial one-way browser updates, and use Protobuf/bidirectional gRPC over mutual TLS for provider agents.

## Rationale

REST is easy to consume and debug from browsers and external integrations. OpenAPI supplies a language-neutral contract, interactive documentation, client generation, and compatibility analysis. Agents need typed, ordered, long-lived, bidirectional streams for commands, heartbeats, status, and logs.

## Consequences

REST and Protobuf contracts are versioned public surfaces. Breaking changes require compatibility planning. OpenAPI is not an alternative transport; it documents the REST transport.

## Private preview exception

The MariaDB preview behind the hosted TLS proxy uses outbound HTTPS with paired device
signatures for presence and [one opt-in Windows job](../development/hosted-windows-job.md).
The job proof binds the entire request in a separate signing context. Only one explicitly
approved node and adapter can claim the pinned recipe for their own workspace. No device
key grants access to the general scheduler or the mTLS command stream.
