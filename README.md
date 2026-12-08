<!--
SPDX-FileCopyrightText: 2026 Kaio Cunha
SPDX-License-Identifier: MIT-0
-->

# Tifo Go service template

A small, standard-library HTTP service created by `tifo app init`. It supplies engineering
defaults, not an application architecture: validated environment configuration,
bounded HTTP requests, structured logs, health checks, graceful shutdown, pinned
development tools, CI, security scans, and a container release pipeline.

The service runs without external infrastructure or third-party Go runtime dependencies.
No database, framework, authentication system, collector, or deployment platform is required.

## Prerequisites

Use Go **1.27.4**, GNU Make, Bash, Git, and curl. The complete quality gate also needs
Docker with BuildKit, enough disk space for tool images, and network access for tools
and vulnerability databases. Go's race detector requires a working C compiler on Linux.
Linux and WSL2 are supported; macOS requires GNU Make and a running Docker engine.
On Windows, use WSL2. Native Windows shells are not supported by the Makefile.

CI uses Ubuntu 24.04. `make` sets `GOTOOLCHAIN=local` and checks the Go version, so an
older installation fails clearly instead of downloading another toolchain silently.
Containers use the same Go patch release. Update the `go` directives, Docker builder,
and this documentation together when upgrading Go; CI reads its version from `go.mod`.

## Quick start

From the generated repository:

```sh
make help
make setup
make test
make run
```

In a second terminal:

```sh
curl --fail localhost:8080/healthz
curl --fail localhost:8080/readyz
```

Both endpoints return `200` and `ok\n` while the service is ready. Press Ctrl+C to
stop; SIGTERM uses the same shutdown path. Runtime configuration comes only from
environment variables. `.env.example` documents defaults and is not loaded automatically.
For a temporary override:

```sh
PORT=9090 LOG_FORMAT=text LOG_LEVEL=debug make run
```

## Structure

```text
.
├── .github/
│   ├── dependabot.yaml
│   └── workflows/{ci,security,release}.yaml
├── .dockerignore
├── .editorconfig
├── .env.example
├── .gitignore
├── .golangci.yaml
├── Dockerfile
├── LICENSES/MIT-0.txt
├── Makefile
├── README.md
├── SECURITY.md
├── app.go                  # listener and shutdown lifecycle
├── app_test.go
├── config.go               # typed, validated environment configuration
├── config_test.go
├── go.mod
├── http.go                 # routes, request limits, correlation, and logging
├── http_test.go
├── main.go                 # process signals and exit status
├── main_test.go
├── template_test.go
├── docs/
│   ├── template-contract.md
│   ├── tifo-integration.md
│   └── production-readiness.md
├── scripts/{container-test,validate-release-tag}.sh
└── tools/
    ├── Dockerfile          # pinned scanner images
    ├── go.mod
    ├── go.sum
    └── actionlint/{go.mod,go.sum}
```

## Developer commands

| Command | Purpose |
| --- | --- |
| `make help` | List documented targets. |
| `make setup` | Download pinned Go tools and build scanner images; installs nothing globally. |
| `make run` | Start the application. |
| `make build` | Build `build/service`; use `VERSION=...` for version metadata. |
| `make fmt` | Apply gofumpt and goimports through golangci-lint. |
| `make fmt-check` | Report formatting differences without changing files. |
| `make lint` | Validate the golangci-lint configuration and run static checks. |
| `make test` | Run unit and local HTTP integration tests. |
| `make test-race` | Run tests with race detection. |
| `make coverage` | Run race-enabled tests and write text and HTML reports under `build/`. |
| `make security` | Run govulncheck, Gitleaks, Trivy configuration checks, and zizmor. |
| `make check` | Run all code, dependency, security, Dockerfile, container, and image checks. |
| `make docker-build` | Build `service:local`; override `IMAGE` and `VERSION` as needed. |
| `make clean` | Delete only the known generated binary, coverage reports, image archive, and SBOM. |

Additional CI building blocks are `make check-code`, `make mod-check`,
`make workflow-lint`, `make docker-lint`, `make docker-test`, `make image-scan`,
and `make sbom`. CI and local validation invoke these same targets. Race-enabled
coverage runs the tests once in the quality gate; unit and race targets remain
available for faster iteration. Coverage is reported without an arbitrary threshold.

Go tools use modern `tool` directives and committed checksums in separate modules.
The application module stays dependency-free. actionlint has its own module because
its YAML API dependency conflicts with golangci-lint's dependency graph when combined.
Formatters are bundled with the pinned golangci-lint version. Scanner versions and
digests live in `tools/Dockerfile`, where Dependabot can update them. Scanner containers
use the caller's user and group IDs so private checkouts do not need world-readable permissions.

## Runtime configuration

| Variable | Default | Validation / meaning |
| --- | --- | --- |
| `PORT` | `8080` | Integer from 1 to 65535; preserved from the original template. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error`, case-insensitive. |
| `LOG_FORMAT` | `json` | `json` or `text`. |
| `SERVICE_NAME` | `service` | Service identity attached to logs. |
| `SHUTDOWN_TIMEOUT` | `10s` | Positive Go duration for draining active requests. |
| `HTTP_READ_HEADER_TIMEOUT` | `5s` | Positive duration, no longer than the read timeout. |
| `HTTP_READ_TIMEOUT` | `15s` | Positive duration for reading the entire request. |
| `HTTP_WRITE_TIMEOUT` | `30s` | Positive response write duration. |
| `HTTP_IDLE_TIMEOUT` | `1m` | Positive keep-alive idle duration. |
| `HTTP_MAX_HEADER_BYTES` | `1048576` | Positive integer; Go's server adds its documented read allowance. |
| `HTTP_MAX_BODY_BYTES` | `1048576` | Positive integer, bytes per request body. |

Unset and empty values use defaults. Invalid settings stop startup with exit code 1
and name the setting without printing its value. There is no complete environment dump.
Timeouts apply to ordinary request/response APIs. Review them before adding streaming,
long-running endpoints, or WebSockets; use `http.ResponseController` for per-request
behavior and supported optional response-writer capabilities.

## Health, request limits, and shutdown

`GET /healthz` is liveness: it reports that the HTTP process can answer and never
checks external dependencies. Its `200` / `ok\n` contract is preserved. `GET /readyz`
returns `200` / `ok\n` when serving, or `503` / `not ready\n` when not ready. Both
responses disable caching. Unsupported methods return `405`, and unknown routes `404`.

Readiness becomes false when shutdown starts. Active requests retain their contexts
and can drain for `SHUTDOWN_TIMEOUT`; the server then forces connections closed and
returns a failure if they did not finish. Startup and server failures also return a
nonzero exit status. Only `main` calls `os.Exit`, after lifecycle cleanup finishes.

The middleware rejects an oversized known `Content-Length` with `413` and wraps all
request bodies with `http.MaxBytesReader`. Handlers that read a chunked or unknown-size
body must handle `*http.MaxBytesError` and return `413` before writing a success response.
Do not discard read errors. Extend readiness with bounded dependency checks only when
real application dependencies exist; keep liveness independent.

## Logging and observability

Logs use `log/slog` and contain `service.name` and the build's `service.version`.
Request logs include method, matched route pattern, response status, duration in
milliseconds, and request ID. They omit raw paths, query strings, bodies, headers,
credentials, and panic values. Unknown routes use the constant `unmatched` label.
Panic recovery logs a stack and panic type; a panic before response headers returns
`500`, and a panic after headers aborts the connection instead of claiming success.

A valid `X-Request-ID` is copied into request context and the response; otherwise the
service generates a random 128-bit identifier. Accepted IDs contain 1–128 ASCII letters,
digits, dots, underscores, or hyphens. Treat caller-provided IDs as correlation only,
never authorization. Access an ID through `requestID(r.Context())` in your handler.

A valid W3C version-00 `traceparent` adds `trace_id` and `parent_span_id` to request
logs. These identify the incoming context; the template does not pretend to create a
server span. The standard library has no OpenTelemetry SDK, exporters, or metrics
backend here. This is intentional for a starter with only health routes and no runtime
dependencies. When real tracing is needed, add maintained `otelhttp` instrumentation
and an optional OTLP exporter, standard `OTEL_*` configuration, bounded shutdown, and
route-pattern metric labels. Local execution must keep working without a collector.

## Testing and static analysis

Tests use `testing` and `httptest`, plus loopback listeners for lifecycle checks.
They cover configuration defaults, overrides and errors, health and readiness, methods,
unknown routes, context preservation, IDs, trace context, body limits, panic handling,
response flushing, listener failure, draining, and forced shutdown. Synchronization
uses channels; timeout bounds detect deadlocks without arbitrary sleeps. Tests require
no internet access or external services after Go is installed.

The curated linter set covers staticcheck, govet, errcheck, bodyclose, contextcheck,
errorlint, gosec, noctx, nilerr, nolintlint, gocritic, misspell, unnecessary conversions,
unused code, and ineffective assignments. `exhaustive` is intentionally deferred:
this starter has no application enum contract. No complexity or function-length rules
are imposed. Every future `nolint` must name the linter and explain the exception.

## Security scans and CI

CI runs formatting, linting, tidy consistency, module verification, compilation,
race-enabled coverage, actionlint, Hadolint, container smoke tests, and container
vulnerability scanning. The Security workflow runs on all pull requests, default
branch pushes, and a weekly schedule; it also supports manual execution. Scheduled
runs rebuild and scan the container even when source code does not change.

The scanners have distinct roles: govulncheck finds reachable Go vulnerabilities,
Gitleaks checks the current source tree for secrets with redacted output, Trivy scans
filesystem configuration and container vulnerabilities, and zizmor checks Actions
security offline. Trivy secret scanning is disabled to avoid duplicating Gitleaks.
Secret history scanning and organization-wide policies remain repository-owner choices.

CodeQL runs automatically for public repositories. Private repositories can opt in by
setting `ENABLE_CODEQL=true` after enabling GitHub Code Security. CodeQL skips fork PRs.
Dependency review requires the GitHub dependency graph. Enable it and set
`ENABLE_DEPENDENCY_REVIEW=true` to run the check. Private repositories also require
GitHub Code Security. The standard read-only scans run independently of these options.

Actions use full commit SHAs, minimal job permissions, timeouts, concurrency limits,
and checkouts without persisted credentials. Caches are not shared between PR and
release jobs. Scanner findings fail their checks at the documented severity; do not
silence a finding without understanding it. See [SECURITY.md](SECURITY.md).

## Containers

```sh
make docker-build
make docker-test
make image-scan
make sbom
```

The builder and non-root distroless Debian 13 runtime are pinned by digest. BuildKit
caches modules and compilation, and the build uses `GOTOOLCHAIN=local`, `-mod=readonly`,
`CGO_ENABLED=0`, and `-trimpath`. It supports the initial missing application `go.sum`
and future committed sums. Debugging information is retained for incident analysis;
size-only stripping with `-s -w` is not used. No shell is included in the runtime.

The service writes logs to stdout and needs no writable filesystem. `make docker-test`
runs it with a read-only root filesystem, dropped capabilities, and no privilege
escalation, checks both endpoints, and verifies a graceful SIGTERM exit. The image
archive and SBOM are local generated outputs under `build/`; never commit them.

## Releases

The Release workflow publishes containers to `ghcr.io/<owner>/<repository>` using
only `GITHUB_TOKEN`. It accepts semantic-version tags such as `v1.2.3` and a manual
run from the default branch. Tagged commits must belong to default-branch history.
It validates source, tests and scans the image, generates an SPDX SBOM, and then
publishes source-SHA and semantic-version tags, OCI metadata, and BuildKit provenance.
No mutable `latest` tag is created. The workflow exposes the registry image digest
in its outputs and job summary; use `image@sha256:...` for an immutable deployment
reference, because registry tags can be moved by an authorized publisher.

The publish build reuses a job-local cache from the scanned build, with identical
source, build arguments, and pinned bases. SBOMs are uploaded as GitHub artifacts;
BuildKit provenance is attached to the image. This does not claim signed GitHub
artifact attestations, which have different availability and permission requirements.
Publishing and deployment are separate: this repository configures no deployment.
Repository owners must authorize who may create release tags and run trusted workflows.

## Dependency updates

Dependabot opens weekly grouped updates for application and tool modules, pinned
GitHub Actions, and Dockerfiles. Action SHA and image digest updates remain reviewable
pull requests; there is no automatic merging. Review major upgrades, run `make check`,
and keep the Go patch version consistent across all modules and the Docker builder.
External application dependencies require a committed root `go.sum`; tool sums are
already committed separately. `make mod-check` detects tidy drift without editing files.

## Tifo provisioning and extension

Tifo currently copies the template unchanged. Rename `module service` in `go.mod` to
your repository path yourself; the provisioning CLI does not substitute it. The tool
modules have their own local identities and do not require application-module renaming.
Add routes in `newMux`, retain the request middleware, and pass request contexts to
outbound calls. Adjust the service name, version strategy, and OCI license metadata
for your application. Keep the existing SPDX notices on starter files.

`.tifo/` stays ignored locally; Tifo syncs state to `tifo/state`, never `main`.
Adopting an existing application does not retrofit this template into that application.
See [Tifo integration and follow-ups](docs/tifo-integration.md) for provisioning boundaries
and [the language-neutral template contract](docs/template-contract.md) for shared defaults.

## License

Starter files use MIT-0 with SPDX headers and [LICENSES/MIT-0.txt](LICENSES/MIT-0.txt).
There is intentionally no root LICENSE that prescribes a license for all future code.
Code you add can use the license you choose.
