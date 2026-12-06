<!--
SPDX-FileCopyrightText: 2026 Kaio Cunha
SPDX-License-Identifier: MIT-0
-->

# Tifo integration and provisioning boundaries

## What provisioning does today

The read-only integration review used Tifo `origin/main` at `bedcd7a`.
[`internal/steps/githubrepo/apply.go:43–90`](https://github.com/muse-verse/tifo/blob/bedcd7a/internal/steps/githubrepo/apply.go#L43-L90)
records the template commit, asks GitHub to generate a repository, records its ID,
attaches the working directory, and applies branch protection.
[`internal/gitx/attach.go:38–108`](https://github.com/muse-verse/tifo/blob/bedcd7a/internal/gitx/attach.go#L38-L108)
fetches and checks out the generated files. Neither path rewrites `go.mod`.

The application therefore starts with `module service`. Rename it manually to the
application's repository path. The relative, isolated tool modules remain valid after
that rename. Service names and OCI repository names are not hardcoded to `muse-verse`;
GitHub workflows derive the image repository and default branch from their event context.

The template continues to serve `/healthz` on `PORT`, default 8080. Existing liveness
probes keep working. `/readyz` is additive; using it for readiness requires a future
change in whichever layer generates probe configuration. No infrastructure exists
in this template, and no Tifo core or remote configuration was changed by this task.

Tifo state stays under `.tifo/`, excluded from Git and Docker builds and synced only
to `tifo/state`. Existing projects adopted by Tifo are not modified to inherit this
template's files. Updating the template also does not update repositories generated
from an older template commit.

## Required follow-ups in Tifo core

1. **Module renaming:** decide whether provisioning should replace `module service`
   and service identity. A rewrite must respect crash recovery: the claim rule compares
   the new repository's initial tree with the recorded template tree in
   [`claim.go:54–101`](https://github.com/muse-verse/tifo/blob/bedcd7a/internal/steps/githubrepo/claim.go#L54-L101).
   Do not silently edit the initial tree before that evidence is recorded safely.
2. **Probe configuration:** preserve `/healthz` for liveness and use `/readyz` for
   readiness when deployment scaffolding is added. Set termination grace longer than
   the application's shutdown budget, with sufficient time for traffic removal.
3. **Repository policy:** configure rulesets, branch protection, required CI and Security
   checks, repository permissions, organization security policies, release-tag controls,
   environment protections, and optional GitHub feature flags during provisioning.
   These settings cannot be enforced by committed template files alone.
4. **Conformance and existing projects:** add a cross-template provisioning test and
   an explicit migration process for existing applications. Do not overwrite adopted
   application files or imply that older generated repositories update automatically.
5. **Other languages:** refine this Go reference before extending the planned language
   catalog. Template selection, additional repositories, and runtime-specific standards
   belong to a separate implementation task.

## Generated private repositories

The core template checks run without paid services or external credentials. CodeQL
defaults to public repositories. Dependency review is opt-in for all repository types
and requires the dependency graph. Private owners must also enable GitHub Code Security. Actions execution
and package publishing still depend on the owner's GitHub policies and normal quotas.

GHCR publishing uses the generated repository's `GITHUB_TOKEN`. Existing package
ownership or organization restrictions can prevent publishing and require an owner to
configure access. Do not work around those restrictions with a permanent personal token.
BuildKit provenance is generated without requiring GitHub's paid artifact-attestation
features. Deployment credentials and infrastructure remain outside this repository.
