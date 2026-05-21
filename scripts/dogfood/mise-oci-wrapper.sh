#!/usr/bin/env bash
# Local-only helper: runs `mise oci ...` inside a Linux container so
# macOS and Windows developers don't need a local Linux VM or a host
# install of mise. CI runs `mise oci` directly on its Linux runner; it
# does not use this script.
#
# Builds a small Debian-based wrapper image with mise + skopeo on first
# invocation, then reuses it. Pinning to the same `MISE_VERSION` baked
# into `Dockerfile.base` (and verified via `min_version` in mise.toml)
# avoids depending on jdxcode/mise Docker Hub publication cadence,
# which lags upstream GitHub releases by days.
#
# Honors CONTAINER_RUNTIME=docker (default) or CONTAINER_RUNTIME=container
# (Apple's `container` CLI on macOS). Sets --platform linux/amd64 for
# `container` because its default platform is arm64 on Apple Silicon.
set -euo pipefail

MISE_VERSION="v2026.5.12"
MISE_SHA256="a238972a3162d710b85b28c324372e96ca4e4b486c81fe78695000d9fbc77c48"
RUNTIME="${CONTAINER_RUNTIME:-docker}"
WRAPPER_IMAGE="coderdev/mise-oci-wrapper:$MISE_VERSION"

# Mount the repo root rather than $PWD: `make -C dogfood/coder` invokes
# the wrapper from dogfood/coder/, but the project mise.toml/mise.lock
# `mise oci build` consumes live at the repo root.
REPO_ROOT="$(git rev-parse --show-toplevel)"

platform_arg=()
if [ "$RUNTIME" = "container" ]; then
	platform_arg=(--platform linux/amd64)
fi

# Build the wrapper image on first invocation. The tag includes the
# mise version so a bump automatically invalidates the cache; the old
# image becomes orphaned and the user can prune it manually.
if ! "$RUNTIME" image inspect "$WRAPPER_IMAGE" >/dev/null 2>&1; then
	echo "[$0] Building $WRAPPER_IMAGE (first-time setup)..." >&2
	build_dir="$(mktemp -d)"
	trap 'rm -rf "$build_dir"' EXIT
	cat >"$build_dir/Dockerfile" <<DOCKERFILE
FROM debian:bookworm-slim
RUN apt-get update -qq && \\
    apt-get install -y -qq --no-install-recommends \\
      ca-certificates curl skopeo && \\
    rm -rf /var/lib/apt/lists/* && \\
    curl -sSLf "https://github.com/jdx/mise/releases/download/${MISE_VERSION}/mise-${MISE_VERSION}-linux-x64" -o /usr/local/bin/mise && \\
    echo "${MISE_SHA256}  /usr/local/bin/mise" | sha256sum -c && \\
    chmod +x /usr/local/bin/mise
ENTRYPOINT ["/usr/local/bin/mise"]
DOCKERFILE
	"$RUNTIME" build "${platform_arg[@]}" -t "$WRAPPER_IMAGE" "$build_dir"
fi

token_arg=()
if [ -n "${GITHUB_TOKEN:-}" ]; then
	token_arg=(-e "GITHUB_TOKEN=$GITHUB_TOKEN")
fi

# Mount ~/.docker when present so skopeo/crane can find registry creds.
# Apple `container` CLI users without Docker Desktop won't have it;
# local builds don't push, so the skip is fine.
docker_config_arg=()
if [ -d "$HOME/.docker" ]; then
	docker_config_arg=(-v "$HOME/.docker:/root/.docker:ro")
fi

exec "$RUNTIME" run --rm "${platform_arg[@]}" \
	-v "$REPO_ROOT":/src -w /src \
	"${docker_config_arg[@]}" \
	-e MISE_EXPERIMENTAL=1 \
	-e MISE_TRUSTED_CONFIG_PATHS=/src \
	"${token_arg[@]}" \
	"$WRAPPER_IMAGE" \
	oci "$@"
