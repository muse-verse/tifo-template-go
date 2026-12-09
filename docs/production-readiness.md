<!--
SPDX-FileCopyrightText: 2026 Kaio Cunha
SPDX-License-Identifier: MIT-0
-->

# Production-readiness refinement report

## Assessment before implementation

Assessed all eight tracked files at template commit `310f312` on 2026-12-06.
The starting code used only the standard library, Go 1.25, one five-second header
read timeout, JSON slog output, two handler tests, and a non-root Debian 12 distroless
image. It had no local quality interface, CI, security workflows, release workflow,
or automated dependency updates. SPDX notices and MIT-0 in `LICENSES/` were preserved.

Two sources of operational risk were checked separately rather than attributing every
problem to missing CI:

- **Application lifecycle and input handling:** original `main.go:23–43` had a header
  timeout, but other limits were unset and a serving goroutine called `os.Exit` on
  failure. JSON logging and `Shutdown` already existed, so a framework or observability
  backend was not needed. The change supplies validated bounds and returns errors
  through a testable lifecycle.
- **Engineering guardrails:** the complete starting tree had no Makefile, linter
  configuration, or `.github` workflows. Existing tests were useful but could not
  enforce dependency integrity, formatting, container safety, or trusted publishing.
  The change adds local commands and workflows that share those commands.

Tifo's provisioning code was reviewed read-only. It does not replace `module service`;
its crash recovery relies on the original template tree. See [the integration review](tifo-integration.md).
No unrelated application architecture, external service, or organization setting was added.

## Implementation decisions

- Preserve `/healthz`, `PORT=8080`, standard-library HTTP, MIT-0 SPDX notices, and `.tifo/` exclusions.
- Add validated environment configuration, bounded HTTP handling, readiness, request IDs,
  safe request/panic logs, request context preservation, and bounded graceful shutdown.
- Keep the application dependency-free. OpenTelemetry exporters and metrics are deferred
  until an application requires them; valid incoming trace context is available in logs.
- Retain debugging information in the binary. Use static compilation and `-trimpath`,
  supported digest-pinned bases, non-root execution, BuildKit caches, and readonly modules.
- Keep Go tools versioned through isolated modern tool modules. actionlint's YAML v4
  API conflicts with the version selected by golangci-lint in one combined module;
  its separate module was tested instead of overriding either tool's dependencies.
- Run scanners with the caller's filesystem identity so mode-0700 checkouts and
  mode-0600 image archives remain private and readable by their scans.
- Scope scanner responsibilities to reduce overlap. Paid GitHub features are opt-in
  for private repositories. Release only from trusted events and default-branch ancestry.
- `exhaustive` is not enabled because the starter has no application enum contract.
  No complexity, function-length, or coverage threshold was introduced.
- One test-only G204 annotation is justified: the release validator test passes malicious
  version strings as literal arguments to a fixed Bash script. It does not evaluate
  them as shell source. No production linter suppression was added.

## Selected versions and sources

Verified official release metadata and registry manifests on 2026-12-06.

| Component | Selected version / basis |
| --- | --- |
| Go | 1.27.4, latest stable release in [official download JSON](https://go.dev/dl/?mode=json). |
| golangci-lint | 2.15.0, built locally with Go 1.27.4; [release](https://github.com/golangci/golangci-lint/releases/tag/v2.15.0). |
| gofumpt / goimports | Bundled with the pinned golangci-lint and locked in `tools/go.sum`; no global installation. |
| govulncheck | `golang.org/x/vuln` v1.10.0, verified against the official Go module proxy. |
| actionlint | 1.7.12, isolated tool module, syntax and shell checks. |
| Hadolint | 2.15.1, digest-pinned image. |
| Gitleaks | 8.30.1, digest-pinned image. |
| Trivy | 0.77.0, digest-pinned image. |
| zizmor | 1.33.1, digest-pinned image, offline workflow analysis. |
| Builder | `golang:1.27.4-alpine`, verified multi-platform manifest digest. |
| Runtime | `gcr.io/distroless/static-debian13:nonroot`, verified multi-platform manifest digest. |
| GitHub runner | Ubuntu 24.04, hosted runner with current action runtimes. |

Action release tags were resolved to their full Git commit SHAs; the exact SHA and
reviewable release version are next to every workflow `uses:` entry. Full image digests
are in the two Dockerfiles. Go tool modules and checksums pin their dependency graphs.

[Go toolchain selection](https://go.dev/doc/toolchain) supports `GOTOOLCHAIN=local`;
[golangci-lint's compatibility policy](https://golangci-lint.run/docs/welcome/faq/)
requires a compiler at least as new as the analyzed source. Building the pinned
linter with Go 1.27.4 satisfies that requirement. Current official GitHub documentation
confirms that [CodeQL](https://docs.github.com/en/code-security/concepts/code-scanning/code-scanning)
and [dependency review](https://docs.github.com/en/code-security/concepts/supply-chain-security/dependency-review)
have different availability in public and private repositories. BuildKit provenance
avoids making paid GitHub artifact attestations a release requirement.

## Validation

Validation used the verified Go 1.27.4 SDK under `/tmp/tifo-go-toolchain/go` on
Linux/amd64. The host had a stale `GOROOT`; commands cleared it and placed the verified
SDK first on `PATH`. No global Go installation or configuration was changed.

The authoritative final gate is `make check` (exit 0): 25 named test functions plus
table cases pass with the race detector and 89.4% statement coverage. Coverage is
reported, not used as an artificial threshold. golangci-lint reports zero issues;
module tidy/verify, actionlint, Hadolint, govulncheck, Gitleaks, Trivy configuration
checks, and zizmor auditor checks pass. The final image scan reports zero **high or
critical** Debian and Go-binary findings; lower severities are not asserted clean.
The SPDX 2.3 SBOM contains 11 package records.

The documented development interface was exercised in a local generated-repository
simulation, not through a new GitHub repository or an actual `tifo app init` remote write:

- Export the complete template snapshot, initialize its Git repository, and rename
  its application module to `example.com/generated-service`.
- Run `make help`, `make setup`, `make check-code`, and `make security` in a mode-0700
  checkout. The Go module rename leaves the isolated development tools functional.
- Deliberately add unformatted valid Go code: `make fmt-check` rejects it without
  changing the file; restore the original source afterward.
- Run the built binary, call both probes with a request ID, and send SIGINT: the
  responses retain the ID, and the process exits 0. Invalid configuration exits 1
  without printing its value.
- Run `make run`, probe the service, and interrupt its foreground process group:
  application logs confirm a drained shutdown. GNU Make itself reports interruption,
  which is expected for Ctrl+C; the separate binary proof verifies process exit 0.
- Add `golang.org/x/text` only in the throwaway generated app to create a real root
  `go.sum`, verify it, build `tifo-generated:with-sum`, and run the read-only/non-root
  container smoke test. The committed template still has no runtime dependency.
- Run `make clean` in the throwaway app: known artifacts disappear; source, `.env`,
  `.tifo/state.yaml`, and an unrelated file under `build/` remain unchanged.

A detached snapshot initially lacked `.git`, so actionlint could not discover its
project. Initializing the fixture to match an actual generated Git repository fixed
that fixture setup; no application workaround was added. The private-checkout proof
also reproduced a real scanner filesystem-access failure, then verified the caller
UID/GID mapping without making private source or archives world-readable.

### Test-first and review evidence

The initial behavior tests failed on missing `Config`, `loadConfig`, `newApplication`,
and middleware/lifecycle APIs before their implementation. A subsequent regression
reproduced a panic after response flushing. The final diff review found two more
HTTP edge cases: panicking after a handler already sent `500`, and recording final
`101 Switching Protocols` as `200`. Both received failing regression cases and now pass.

The one diff review covered runtime behavior, lifecycle cleanup, privacy of logs,
request limits, the release trust boundary, optional paid features, pinned versions,
module isolation, Docker file permissions, and documentation. The test-only G204
annotation above is the only added scanner suppression and has an explicit reason.
No shipped threshold or repository rule was reduced.

### Actual command output tails

The following sections contain the last ten lines of the recorded output (or all
lines when fewer were emitted). The environment prefix used for Go/Make commands was:

```sh
env -u GOROOT PATH="/tmp/tifo-go-toolchain/go/bin:$PATH" <command>
```

No final gate command listed below was skipped. The generated proof programs were
local test harnesses under `/tmp`; their checked behaviors are described above.


#### `make help`

Exit: 0.

```text
workflow-lint      Validate GitHub Actions syntax with actionlint.
docker-lint        Lint both Dockerfiles with the pinned Hadolint image.
security           Scan Go vulnerabilities, secrets, configuration, and Actions security.
docker-build       Build the production image using BuildKit and pinned base images.
docker-test        Verify non-root, read-only startup, probes, and SIGTERM shutdown.
image-scan         Scan the already-built image for high and critical vulnerabilities.
sbom               Generate an SPDX JSON SBOM for the already-built image.
check-code         Run the code quality gate, including race tests once.
check              Run the complete local quality and security gate; requires Docker and network access.
clean              Remove only known generated files; preserve source, environment files, and caches.
```

#### `make setup`

Exit: 0.

```text
make[1]: Entering directory '/home/kaiocunha/projects/kaiohenricunha/tifo-template-go/.claude/worktrees/production-readiness'
docker build --quiet --target hadolint -f tools/Dockerfile -t tifo-go-tools-hadolint .
sha256:046fecd418fe2accc661d6a7c4a1ef310045fe0f081a427072b961dfb260c3b4
docker build --quiet --target gitleaks -f tools/Dockerfile -t tifo-go-tools-gitleaks .
sha256:88c65da6646d7b88ea3ead3a4a73c27f5158a84929491f6866efde8ada49baa6
docker build --quiet --target trivy -f tools/Dockerfile -t tifo-go-tools-trivy .
sha256:a01506a7df381d627eba0116d8ee253b50dc8f39e5519fe70549b6bce742ed67
docker build --quiet --target zizmor -f tools/Dockerfile -t tifo-go-tools-zizmor .
sha256:eb6d8e5463d114a0435d59c2da129cae16e3305e315d84c67a2aadab4d43c9fb
make[1]: Leaving directory '/home/kaiocunha/projects/kaiohenricunha/tifo-template-go/.claude/worktrees/production-readiness'
```

#### `make check`

Exit: 0.

```text
│            Target             │   Type   │ Vulnerabilities │
├───────────────────────────────┼──────────┼─────────────────┤
│ /scan/image.tar (debian 13.8) │  debian  │        0        │
├───────────────────────────────┼──────────┼─────────────────┤
│ service                       │ gobinary │        0        │
└───────────────────────────────┴──────────┴─────────────────┘
Legend:
- '-': Not scanned
- '0': Clean (no security findings detected)

```

#### `make sbom`

Exit: 0.

```text
docker build --quiet --target trivy -f tools/Dockerfile -t tifo-go-tools-trivy .
sha256:294ac050124491254fa53ab9f411b891c5aa959fe7bbceb06206cafd8f390a3f
docker save "service:local" -o build/image.tar
docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges --user "$(id -u):$(id -g)" --tmpfs /tmp -v "/home/kaiocunha/projects/kaiohenricunha/tifo-template-go/.claude/worktrees/production-readiness/build:/scan:ro" tifo-go-tools-trivy --cache-dir /tmp/trivy image --input /scan/image.tar --format spdx-json > build/sbom.spdx.json
2026-12-06T20:44:31Z	INFO	"--format spdx-json" disables security scanning. Specify "--scanners vuln" explicitly if you want to include vulnerabilities in the "spdx-json" report.
2026-12-06T20:44:31Z	INFO	Detected OS	family="debian" version="13.8"
2026-12-06T20:44:31Z	INFO	Number of language-specific files	num=1
```

#### `go test -run 'TestPanicAfterHeadersAbortsTheResponse|TestRequestLogPreservesSwitchingProtocolsStatus' ./... (before the fix)`

Exit: 1, expected regression failure.

```text
--- FAIL: TestPanicAfterHeadersAbortsTheResponse (0.00s)
    --- FAIL: TestPanicAfterHeadersAbortsTheResponse/Internal_Server_Error (0.00s)
        http_test.go:184: expected ErrAbortHandler after headers, got <nil>
--- FAIL: TestRequestLogPreservesSwitchingProtocolsStatus (0.00s)
    http_test.go:201: the final 101 response status was lost: {"time":"2026-12-06T17:42:42.356729574-03:00","level":"INFO","msg":"request completed","method":"GET","route":"unmatched","status":200,"duration_ms":0.001,"request_id":"f8c3cabdfcc1a963c7c33e8c81f9d51b"}
FAIL
FAIL	service	0.005s
FAIL
```

#### `go test -run 'TestPanicAfterHeadersAbortsTheResponse|TestRequestLogPreservesSwitchingProtocolsStatus' ./... (after the fix)`

Exit: 0.

```text
ok  	service	0.031s
```

#### `Generated repository: make check-code and make security`

Exit: 0 after initializing the Git fixture.

```text
- '-': Not scanned
- '0': Clean (no security findings detected)

docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user "$(id -u):$(id -g)" -v "/tmp/tifo-generated-xty3ia8x:/src:ro" tifo-go-tools-zizmor --offline --no-progress --persona auditor /src/.github/workflows
 INFO zizmor: 🌈 zizmor v1.33.1
 INFO audit: zizmor: 🌈 completed /src/.github/workflows/ci.yaml
 INFO audit: zizmor: 🌈 completed /src/.github/workflows/release.yaml
 INFO audit: zizmor: 🌈 completed /src/.github/workflows/security.yaml
No findings to report. Good job!
exit=0
```

#### `python3 /tmp/tifo-generated-proof.py`

Exit: 0.

```text
#14 naming to docker.io/library/tifo-generated:with-sum done
#14 unpacking to docker.io/library/tifo-generated:with-sum 0.1s done
#14 DONE 0.7s
exit=0
$ bash scripts/container-test.sh tifo-generated:with-sum
PASS: /healthz returns ok
PASS: /readyz returns ok
PASS: non-root container, read-only root filesystem, and graceful SIGTERM exit
exit=0
PASS: generated module rename, future go.sum support, and read-only container operation
```

#### `python3 /tmp/tifo-make-proof.py`

Exit: 0.

```text
go run .
{"time":"2026-12-06T17:46:56.356649822-03:00","level":"INFO","msg":"listening","service.name":"service","service.version":"dev","addr":"[::]:52851"}
{"time":"2026-12-06T17:46:56.425485812-03:00","level":"INFO","msg":"request completed","service.name":"service","service.version":"dev","method":"GET","route":"GET /healthz","status":200,"duration_ms":0.008,"request_id":"0e7185799ca3f3c3d6328383fe2f0eef"}
{"time":"2026-12-06T17:46:56.426692805-03:00","level":"INFO","msg":"stopping","service.name":"service","service.version":"dev"}
{"time":"2026-12-06T17:46:56.426870383-03:00","level":"INFO","msg":"stopped","service.name":"service","service.version":"dev"}
make: *** [Makefile:36: run] Error 1
PASS: make run starts the application and Ctrl+C drains it
$ make clean
rm -f build/service build/coverage.out build/coverage.html build/image.tar build/sbom.spdx.json
PASS: clean removes known artifacts and preserves source, .env, Tifo state, and unrelated output
```

#### `dotbabel quality check --profile fast --allow-project-commands`

Exit: 1; tool-only module detection limitation.

```text
  fail correctness.compile [checked] — go: warning: "./..." matched no packages
no packages to test
  fail correctness.lint [checked] — go: warning: "./..." matched no packages
no packages to vet

tools/actionlint:go / hard
  fail correctness.compile [checked] — go: warning: "./..." matched no packages
no packages to test
  fail correctness.lint [checked] — go: warning: "./..." matched no packages
no packages to vet
```

#### `dotbabel quality check --profile fast --path go.mod --allow-project-commands`

Exit: 0; root Go component compile and lint checked.

```text
  info semantic.dynamic_types [skipped] — agent review is required
  info semantic.ignored_errors [skipped] — agent review is required
  info semantic.lifecycle [skipped] — agent review is required
  info semantic.swallowed_errors [skipped] — agent review is required
  info semantic.unbounded_concurrency [skipped] — agent review is required
  info semantic.unchecked_assertions [skipped] — agent review is required

.:go / hard
  pass correctness.compile [checked] — check passed
  pass correctness.lint [checked] — check passed
```

Additional checks passed: local Markdown links, SPDX notices on authored files,
ignore rules (including tracked `.env.example`), full action SHAs, checkout credential
settings, timeout presence, `bash -n` for both scripts, and `git diff --check`.
Configured action input names were checked against each action's source at its exact
pinned SHA. The scope-only `*.go` dotbabel run selected no component and is not used
as evidence of compilation or linting.

## Security improvements

| Area | Implemented control | Evidence |
| --- | --- | --- |
| HTTP resource bounds | Header/read/write/idle timeouts; header/body limits; bounded shutdown. | Configuration, handler, and lifecycle tests. |
| Logs | No raw URL/body/auth logging; validated IDs; panic type/stack without panic values. | Request and panic tests. |
| Application identity | Numeric non-root UID/GID; no writable root requirement; dropped capabilities in smoke tests. | Container probe and termination checks. |
| Dependencies | Locked Go tools, readonly application builds, tidy consistency, module verification. | `make check`. |
| Workflow execution | Full SHA pins, minimal permissions, no persisted checkout credentials, no PR-to-release cache. | actionlint and zizmor auditor. |
| Releases | Trusted tag/default-branch events, source ancestry, validated semantic versions, pre-publish scans, SBOM, provenance, digest output. | Static validation and tag tests; remote publishing unexecuted. |
| Maintenance | Grouped weekly Dependabot updates and scheduled security/image scans. | Committed workflow configuration; remote schedule unexecuted. |

## Remaining limitations and unexecuted checks

- The owner later authorized pushing the branch and running hosted PR checks.
  GitHub Dependency Review received HTTP 403 with the default repository settings.
  The workflow now requires explicit opt-in after the dependency graph is enabled.
  GHCR permissions, published provenance, and remote Tifo provisioning still need
  verification.
- Local runtime and containers were tested on Linux/amd64. Native macOS and other
  architectures were not executed. The selected base manifests support multiple
  Linux architectures, but manifest availability is not a runtime test.
- The auxiliary **unscoped** dotbabel fast checker misclassifies the two tool-only
  modules as application packages and fails with `no packages to test/vet`. A root
  Go-module-scoped run checks compilation and linting successfully. `make check`
  additionally verifies every tool module and is the template's complete gate.
  No dotbabel configuration or code was changed to hide the detection limitation.
- Complexity, function size, type-specific measurements, mutation scores, and other
  metrics without configured authoritative tools are not claimed as passed. The
  normal semantic diff review is separate from those tool measurements.
- OpenTelemetry exporters, emitted spans, metrics, and collector lifecycle tests are
  intentionally absent because the service has no telemetry SDK dependency. Incoming
  trace correlation is logged accurately; adding an SDK is an application decision.
- Registry tags are mutable unless owners enforce additional registry policy. Use the
  exposed digest for immutable deployment references. GitHub-signed artifact attestations
  are not claimed; the release workflow generates BuildKit provenance.
- The secret scan covers the current tree, not complete Git history. Repository policy,
  required status checks, release permissions, and organization security remain owner
  or Tifo-provisioning responsibilities.

## Tifo core and shared-template follow-ups

[Tifo integration](tifo-integration.md) records the module-placeholder decision,
crash-recovery implications, `/readyz` probe adoption, repository policies, and migration
or conformance work for existing projects. No Tifo core change was authorized here.
[The language-neutral contract](template-contract.md) records developer target names,
health and configuration contracts, observability, container behavior, quality gates,
release metadata, licensing, and a future conformance-test outline for other templates.

## Final repository tree

```text
tifo-template-go/
├── .dockerignore
├── .editorconfig
├── .env.example
├── .github/
│   ├── dependabot.yaml
│   └── workflows/
│       ├── ci.yaml
│       ├── release.yaml
│       └── security.yaml
├── .gitignore
├── .golangci.yaml
├── Dockerfile
├── LICENSES/
│   └── MIT-0.txt
├── Makefile
├── README.md
├── SECURITY.md
├── app.go
├── app_test.go
├── config.go
├── config_test.go
├── docs/
│   ├── production-readiness.md
│   ├── template-contract.md
│   └── tifo-integration.md
├── go.mod
├── http.go
├── http_test.go
├── main.go
├── main_test.go
├── scripts/
│   ├── container-test.sh
│   └── validate-release-tag.sh
├── template_test.go
└── tools/
    ├── Dockerfile
    ├── actionlint/
    │   ├── go.mod
    │   └── go.sum
    ├── go.mod
    └── go.sum
```

## Files added and modified

| Change | File |
| --- | --- |
| Modified | `.dockerignore` |
| Added | `.editorconfig` |
| Added | `.env.example` |
| Added | `.github/dependabot.yaml` |
| Added | `.github/workflows/ci.yaml` |
| Added | `.github/workflows/release.yaml` |
| Added | `.github/workflows/security.yaml` |
| Modified | `.gitignore` |
| Added | `.golangci.yaml` |
| Modified | `Dockerfile` |
| Added | `Makefile` |
| Modified | `README.md` |
| Added | `SECURITY.md` |
| Added | `app.go` |
| Added | `app_test.go` |
| Added | `config.go` |
| Added | `config_test.go` |
| Added | `docs/production-readiness.md` |
| Added | `docs/template-contract.md` |
| Added | `docs/tifo-integration.md` |
| Modified | `go.mod` |
| Added | `http.go` |
| Added | `http_test.go` |
| Modified | `main.go` |
| Modified | `main_test.go` |
| Added | `scripts/container-test.sh` |
| Added | `scripts/validate-release-tag.sh` |
| Added | `template_test.go` |
| Added | `tools/Dockerfile` |
| Added | `tools/actionlint/go.mod` |
| Added | `tools/actionlint/go.sum` |
| Added | `tools/go.mod` |
| Added | `tools/go.sum` |

`LICENSES/MIT-0.txt` is unchanged. No root LICENSE, runtime library dependency,
infrastructure manifest, or speculative package directory was added.
