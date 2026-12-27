#!/usr/bin/env bash
# One-time setup from an already authenticated, private operator terminal.
set -euo pipefail
set +x
: "${VAULT_ADDR:?Set a trusted HTTPS endpoint}"
[[ "$VAULT_ADDR" == https://* && "${VAULT_SKIP_VERIFY:-false}" == false ]]
issuer=$(kubectl get --raw /.well-known/openid-configuration | python3 -c 'import sys,json; print(json.load(sys.stdin)["issuer"])')
# Only the public verification key is required. Never read a signing key.
: "${PUBLIC_PEM:?Supply the Kubernetes service account public verification PEM}"
grep -q '^-----BEGIN PUBLIC KEY-----' "$PUBLIC_PEM"
vault auth enable -path=betweenus jwt
vault write auth/betweenus/config jwt_validation_pubkeys=@"$PUBLIC_PEM" bound_issuer="$issuer"
vault policy write betweenus-wrap - <<'POLICY'
path "sys/wrapping/wrap" {
  capabilities = ["update"]
  min_wrapping_ttl = "600s"
  max_wrapping_ttl = "168h"
}
POLICY
vault write auth/betweenus/role/betweenus role_type=jwt user_claim=sub \
  bound_subject=system:serviceaccount:betweenus:betweenus bound_audiences=betweenus \
  token_policies=betweenus-wrap token_no_default_policy=true token_ttl=5m token_explicit_max_ttl=5m
