<!--
SPDX-FileCopyrightText: 2026 Kaio Cunha
SPDX-License-Identifier: MIT-0
-->

# Language-neutral template contract

This Go template is the first reference for these conventions. Other language
implementations are planned separately; this file does not claim they exist.

## Developer interface

Expose `make help`, `setup`, `run`, `build`, `fmt`, `fmt-check`, `lint`, `test`,
`test-race` (or an explicitly documented runtime equivalent), `coverage`, `security`,
`check`, `docker-build`, and `clean`. Pin tools in the language's supported dependency
management system. `fmt-check` must not write files. `clean` removes only known
outputs. The complete local gate and CI must call the same underlying commands.

## Runtime interface

- Bind the HTTP service to `PORT`, default 8080, and validate configuration at startup.
- Provide `GET /healthz`: `200`, text `ok\n`, without external dependency checks.
- Provide `GET /readyz`: `200`, text `ok\n`, when ready; `503` when not ready.
- Stop advertising readiness before draining requests on SIGTERM or the local stop signal.
- Bound request headers, bodies, reads, writes, idle connections, and shutdown time.
- Use environment configuration; examples must not contain real secrets or require a dotenv library.
- Use `LOG_LEVEL`, `LOG_FORMAT`, `SERVICE_NAME`, and `SHUTDOWN_TIMEOUT` consistently.
- Document `HTTP_*` settings and runtime-specific differences instead of pretending
  that different runtimes implement identical timeout semantics.

## Observability and security

Use structured logs with service name, version, request ID, HTTP status, route pattern,
and duration. Avoid raw URLs, query strings, bodies, authorization values, credentials,
and panic or exception values that might contain sensitive data. Validate external
correlation identifiers. If incoming trace context is logged without creating a server
span, identify the parent span correctly. Do not invent telemetry that was not produced.

Telemetry exporters must be optional, vendor-neutral, compatible with standard OTLP
and `OTEL_*` configuration, and bounded at shutdown. The base application must start
without collectors, databases, cloud accounts, or other external infrastructure.

Run formatting, static checks, deterministic tests, applicable concurrency checks,
module or lockfile consistency, vulnerability checks, secret detection, workflow
validation, Dockerfile linting, and container smoke tests. Report coverage without
inventing a numeric threshold. Use scheduled security scans and reviewed dependency
updates. Paid GitHub features must be optional for generated private repositories.

## Containers and releases

Use a minimal supported runtime with a numeric non-root identity, direct process
entrypoint, no embedded credentials, and no requirement for a writable root filesystem.
Pin base-image digests and update them automatically through reviewed pull requests.
Build reproducibly with appropriate module locking and source-path trimming.

Release only from trusted repository events. Validate semantic tags and source ancestry.
Use least-privilege job tokens and no permanent cloud credentials. Produce an image
with source-SHA and version tags, OCI source and revision metadata, an SBOM, provenance,
and an exposed immutable digest. Publishing does not imply deployment. Do not let an
untrusted PR populate a cache consumed by a privileged release job.

## Licensing, Tifo state, and conformance

Keep the starter's MIT-0 SPDX notices and `LICENSES/MIT-0.txt`; leave the application
owner free to choose the license of new code. Keep `.tifo/` ignored in Git and Docker
contexts. Tifo owns provisioning progress; the application must not use that directory
as its runtime datastore.

A future cross-language conformance suite should generate a repository, use its
documented setup and quality gate, build the container, verify non-root/read-only
operation, call both health endpoints, test invalid configuration, send SIGTERM,
and inspect source/version metadata, SBOMs, and release permissions. This repository
implements the Go tests and container smoke test; a fleet-wide conformance runner
belongs to Tifo core and is not implemented here.
