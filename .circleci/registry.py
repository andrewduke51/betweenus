"""Verify a single-platform Docker Hub manifest independently."""
import hashlib
import json
import sys
import os
from urllib.request import Request, urlopen
from urllib.error import HTTPError

repo = "andrewduke51/betweenus"
auth = "https://auth.docker.io/token?service=registry.docker.io&scope=repository:" + repo + ":pull,push"
entry = json.load(open(os.environ["REGISTRY_AUTH_FILE"]))["auths"]["docker.io"]["auth"]
token = json.load(urlopen(Request(auth, headers={"Authorization":"Basic " + entry}), timeout=15))["token"]
headers = {"Authorization": "Bearer " + token, "Accept": "application/vnd.docker.distribution.manifest.v2+json"}

def fetch(path):
    req = Request("https://registry-1.docker.io/v2/" + repo + path, headers=headers)
    return urlopen(req, timeout=20).read()

try:
    raw = fetch("/manifests/" + sys.argv[1])
except HTTPError as error:
    if error.code != 404:
        raise
    print("absent")
    sys.exit()
config = json.loads(raw)["config"]["digest"]
# Platform was checked locally. Compare the registry config ID as well.
if len(sys.argv) > 2 and config != sys.argv[2]:
    sys.exit("Unexpected remote config")
print("sha256:" + hashlib.sha256(raw).hexdigest())
