#!/bin/bash
# Rebuilds the challenge package the manager uploads to the worker.
#
# The manager reads <directory name>.zip next to this script, so the archive is
# named after the challenge directory. It is already committed. Run this after
# changing chal.py, requirements.txt, foundry.toml or the contracts in src/.
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

ARCHIVE_NAME="$(basename "$PWD").zip"
SCRIPT_NAME="$(basename "$0")"

rm -f "$ARCHIVE_NAME"

# Flat archive, no wrapper directory, because the worker extracts it straight
# into the instance working directory and expects chal.py at the root.
zip -r "$ARCHIVE_NAME" \
	chal.py \
	requirements.txt \
	foundry.toml \
	src \
	-x "*__pycache__*" \
	-x "*.pyc" >/dev/null

echo "built $ARCHIVE_NAME"
