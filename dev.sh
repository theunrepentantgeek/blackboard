#!/usr/bin/env bash

set -euo pipefail

GIT_ROOT="$(git rev-parse --show-toplevel)"
TOOL_DEST="$GIT_ROOT/tools"

export GOLANGCI_LINT_CACHE="$GIT_ROOT/.golangci-lint-cache"

if [[ ${BLACKBOARD_DEVCONTAINER:-} != 1 ]]; then
	bash "$GIT_ROOT/.devcontainer/install-dependencies.sh" --skip-installed
	export PATH="$TOOL_DEST:$PATH"
fi

SHELL="${SHELL:-/bin/bash}"

if [[ ${1:-} == "-c" ]]; then
	"$SHELL" "$@"
	exit
fi

echo "Entering $SHELL with expanded PATH (use 'exit' to quit)."
echo "Try running 'task --list' to see possible commands."
"$SHELL"
