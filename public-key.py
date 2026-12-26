"""Convert the cluster's single public RSA verification key to PEM."""
import base64
import json
import sys
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import rsa

def integer(value):
    return int.from_bytes(base64.urlsafe_b64decode(value + "==="), "big")

key, = json.load(sys.stdin)["keys"]
if key["kty"] != "RSA":
    raise SystemExit("Review the cluster signing configuration")
public = rsa.RSAPublicNumbers(integer(key["e"]), integer(key["n"])).public_key()
sys.stdout.buffer.write(public.public_bytes(
    serialization.Encoding.PEM, serialization.PublicFormat.SubjectPublicKeyInfo))
