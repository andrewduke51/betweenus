#!/usr/bin/env bash
set -euo pipefail
set +x
[[ $CIRCLE_PROJECT_USERNAME/$CIRCLE_PROJECT_REPONAME == andrewduke51/betweenus ]]
[[ $CIRCLE_BRANCH == main && -z ${CIRCLE_PULL_REQUEST:-} && $(uname -m) == x86_64 ]]
[[ $(git rev-parse HEAD) == "$CIRCLE_SHA1" && $PIPELINE =~ ^[0-9]+$ ]]
# Reject stale webhook reruns before starting the build or registry login.
head_sha=$(curl -fsS --max-time 15 -H "Accept: application/vnd.github.sha" "https://api.github.com/repos/andrewduke51/betweenus/commits/main?ref=$CIRCLE_SHA1")
[[ $head_sha == "$CIRCLE_SHA1" ]]
repo=docker.io/andrewduke51/betweenus
image=localhost/betweenus:$CIRCLE_SHA1
tmp=$(mktemp -d)
export REGISTRY_AUTH_FILE="$tmp/auth.json"
p(){ podman --cgroup-manager=cgroupfs "$@"; }
cleanup(){
  if [[ -s $tmp/id ]]; then p rm -f "$(cat "$tmp/id")" >/dev/null || true; fi
  rm -f "$tmp/binary" "$tmp/auth.json" "$tmp/id" "$tmp/ca.crt" "$tmp/digest"
  rmdir "$tmp"
}
trap cleanup EXIT
p build --format docker --label "org.opencontainers.image.revision=$CIRCLE_SHA1" -t "$image" .
[[ $(p inspect --format '{{.Os}}/{{.Architecture}}' "$image") == linux/amd64 ]]
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=fixture.invalid -keyout /dev/null -out "$tmp/ca.crt" 2>/dev/null
p run -d --cidfile "$tmp/id" --read-only --cap-drop ALL -p 127.0.0.1::8080 \
  -v "$tmp/ca.crt:/trust/ca.crt:ro" -e ORIGIN=http://127.0.0.1:8080 -e VAULT_ADDR=https://fixture.invalid "$image"
p cp "$(cat "$tmp/id"):/betweenus" "$tmp/binary"
[[ $(sha256sum "$tmp/binary" | cut -d" " -f1) == "$(cat proof/verified.sha256)" ]] || { echo "Binary differs from scanned build"; exit 1; }
url=http://$(p port "$(cat "$tmp/id")" 8080/tcp)
curl --retry 5 --retry-connrefused -fsS "$url/healthz"
curl -fsS -H 'Host: 127.0.0.1:8080' "$url/" | grep -q BetweenUs
curl -fsS -H 'Host: 127.0.0.1:8080' "$url/app.js" | grep -q AES-GCM
echo "linux/amd64 container smoke passed"
printf '%s' "$DOCKER_PASS" | p login --username "$DOCKER_USER" --password-stdin docker.io
unset DOCKER_PASS DOCKER_USER
digest=
config=sha256:$(p image inspect --format "{{.Id}}" "$image" | sed "s/^sha256://")
for tag in "1.$PIPELINE" "sha-$CIRCLE_SHA1" latest; do
  if [[ $tag == latest ]]; then
    [[ $(curl -fsS --max-time 15 -H "Accept: application/vnd.github.sha" https://api.github.com/repos/andrewduke51/betweenus/commits/main?ref=$CIRCLE_SHA1) == "$CIRCLE_SHA1" ]] || { echo "Main head check failed"; exit 1; }
  elif [[ $(python3 .circleci/registry.py "$tag") != absent ]]; then
    echo "Refusing to overwrite $tag"; exit 1
  fi
  p push --digestfile "$tmp/digest" "$image" "docker://$repo:$tag"
  digest=${digest:-$(cat "$tmp/digest")}
  [[ $digest == "$(cat "$tmp/digest")" ]] || { echo "Push digest mismatch"; exit 1; }
  for delay in 0 2 4 8 16; do
    sleep "$delay"
    observed=$(python3 .circleci/registry.py "$tag" "$config") || continue
    [[ $observed == "$digest" ]] && break
  done
  [[ ${observed:-} == "$digest" ]] || { echo "Registry verification failed for $tag"; exit 1; }
  echo "$repo:$tag $digest"
done
mkdir -p release
printf '%s@%s\n' "$repo" "$digest" > release/image
