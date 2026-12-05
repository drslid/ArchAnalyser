#!/bin/sh
# ArchAnalyser installer: one Docker container and its data volume, then the code that creates the administrator.
#
#   curl -fsSL https://raw.githubusercontent.com/drslid/archanalyser/main/install.sh | sh
#
# Run it again to update: the container is replaced, the data stays in the volume.
# Settings, from the environment:
#   ARCHANALYSER_PORT (8080)  ARCHANALYSER_BIND (127.0.0.1, 0.0.0.0 for other machines: put TLS in front)
#   ARCHANALYSER_URL (http://localhost:PORT, the address people open)  ARCHANALYSER_NAME (archanalyser)  ARCHANALYSER_VOLUME (archanalyser-data)
#   ARCHANALYSER_IMAGE (ghcr.io/drslid/archanalyser:latest)  ARCHANALYSER_REPO (drslid/archanalyser, sources when no image can be pulled)
#   ARCHANALYSER_DOCKER_ARGS (extra "docker run" arguments, e.g. "-v $HOME/.aws:/home/nonroot/.aws:ro")
set -eu

PORT=${ARCHANALYSER_PORT:-8080}
BIND=${ARCHANALYSER_BIND:-127.0.0.1}
NAME=${ARCHANALYSER_NAME:-archanalyser}
VOLUME=${ARCHANALYSER_VOLUME:-archanalyser-data}
REPO=${ARCHANALYSER_REPO:-drslid/archanalyser}
IMAGE=${ARCHANALYSER_IMAGE:-ghcr.io/$REPO:latest}
URL=${ARCHANALYSER_URL:-http://localhost:$PORT}
BIN=/usr/local/bin/archanalyser

say() { printf '%s\n' "$*"; }
die() {
	printf 'ArchAnalyser installation: %s\n' "$*" >&2
	exit 1
}

command -v docker >/dev/null 2>&1 || die "Docker is required: https://docs.docker.com/engine/install/"
docker info >/dev/null 2>&1 || die "Docker does not answer: is the service running, and may this user use it?"

if docker pull -q "$IMAGE" >/dev/null 2>&1; then
	say "Image: $IMAGE"
else
	# no published image: build from this checkout, or from the GitHub archive
	IMAGE=archanalyser:local
	here=$(dirname "$0")
	if [ -f "$here/Dockerfile" ] && [ -f "$here/cmd/archanalyser/main.go" ]; then
		src=$here
	else
		command -v curl >/dev/null 2>&1 || die "curl is required to download the sources"
		src=$(mktemp -d)
		trap 'rm -rf "$src"' EXIT
		say "Downloading the sources of https://github.com/$REPO"
		curl -fsSL "https://github.com/$REPO/archive/refs/heads/main.tar.gz" | tar -xz -C "$src" --strip-components=1
	fi
	say "Building the image (a few minutes the first time)"
	docker build -q -t "$IMAGE" "$src" >/dev/null || die "the image build failed"
fi

if docker container inspect "$NAME" >/dev/null 2>&1; then
	say "Replacing the container $NAME (the data stays in the volume $VOLUME)"
	docker rm -f "$NAME" >/dev/null
fi
# shellcheck disable=SC2086 # ARCHANALYSER_DOCKER_ARGS is a list of arguments on purpose
docker run -d --name "$NAME" --restart unless-stopped \
	-p "$BIND:$PORT:8080" -v "$VOLUME:/data" -e ARCHANALYSER_PUBLIC_URL="$URL" \
	--read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
	${ARCHANALYSER_DOCKER_ARGS:-} "$IMAGE" >/dev/null

i=0
until docker exec "$NAME" "$BIN" healthcheck >/dev/null 2>&1; do
	i=$((i + 1))
	[ "$i" -le 60 ] || die "ArchAnalyser did not start, see: docker logs $NAME"
	sleep 1
done

code=$(docker exec "$NAME" "$BIN" admin setup-code 2>/dev/null) || code=
say ""
say "ArchAnalyser is running: $URL"
if [ -n "$code" ]; then
	say ""
	say "  Setup code: $code   (valid 24 hours)"
	say ""
	say "Open the address, enter the code, create the administrator account,"
	say "then scan the QR code with an authenticator app (mandatory for administrators)."
	say "New code: docker exec $NAME $BIN admin setup-code"
else
	say "ArchAnalyser is already set up: sign in at $URL"
fi
