set -eu
project="vish-test-$(date +%s)-$$"
trap 'docker compose -p "$project" down -v' EXIT
docker compose -p "$project" run --build --rm tests
