# BetweenUs

*Pssst! A little secret between us.*

Links expire after 24 hours by default. Open **Change expiration** to choose 10 minutes, 1 hour, 24 hours or 1 week. POST /wrap accepts only 600, 3600, 86400 or 604800 seconds. The server checks Vault wrap_info.ttl before returning a link. Before upgrading, update only the betweenus-wrap policy using the policy block in setup-vault.sh and verify the system lease ceiling allows 168h. Keep the login token at five minutes. Monitor storage during the longer retention window.
**One link. One reveal. No account or separate key exchange.** BetweenUs is designed to let you share a secret without giving the service the key to read it. The recipient can open the page and wait until they are ready to select **Reveal**.

Private prototype. The Go API and browser flow have been tested against a TLS fixture. Private staging verified the original image with Vault. Independent security review is pending. Use synthetic messages only.

## How sharing will work

1. **Create.** The sender's browser will use Web Crypto to generate a fresh random 256-bit AES-GCM key and 96-bit nonce for each secret. It will encrypt the message locally and send only the ciphertext, including its authentication tag, and nonce to the same-origin Go API along with the expiry. The private preview uses loopback through a Kubernetes tunnel. Any future public endpoint must use HTTPS.
2. **Wrap.** Go will send that encrypted payload to HashiCorp Vault over TLS using `sys/wrapping/wrap` with a short time to live (TTL). Vault will return a single-use wrapping token.
3. **Share.** The browser will put the token and decryption key in the URL fragment, after the `#`. Browsers omit this fragment from HTTP requests. Opening the page or fetching a link preview with GET will leave the secret untouched.
4. **Reveal.** Only an explicit **Reveal** action will POST the wrapping token to Go. Go will use it to unwrap the payload in Vault and return the ciphertext and nonce. The recipient's browser will authenticate and decrypt the message locally. During normal operation, the decryption key stays out of the backend.
5. **Poof!** A consumed or expired token will show **Poof!** A successful unwrap consumes the token even if the response never reaches the recipient.

## What to trust

Treat the full link like the secret itself. Anyone who gets it can reveal the message first. Use a trusted channel. A recipient can still save a copy, and a one-time unwrap cannot guarantee secure deletion everywhere.

Both parties must trust their browsers and the JavaScript the site serves. Compromised code could read the key or plaintext. Browser-side encryption alone does not establish a zero-knowledge guarantee.

## Planned safeguards

- Keep Vault internal with no public API or dashboard. Give Go a dedicated Kubernetes service account and a least-privilege Vault policy.
- Exclude plaintext, wrapping tokens, decryption keys and full share URLs from logs, traces and error reports. Future metrics will track only privacy-safe aggregates such as counts of successful reveals and expired requests.
- Backups and Vault audit logging are deferred to a separate operations phase. Review audit output for sensitive fields before enabling it.

## Local tests

Use Go 1.25+ and Python with Playwright. Run these in a disposable environment with loopback port 8080 free.

```sh
go vet ./...
go test ./...
python3 -m venv .venv
. .venv/bin/activate
python3 -m pip install playwright
python3 -m playwright install chromium
BROWSER_TEST=1 go test -count=1 -v ./...
podman build --format docker -t localhost/betweenus:preview .
```

The browser test runs the embedded UI and API on loopback with a test-only Vault substitute. It opens the generated link twice. No real messages or credentials are needed. The CircleCI configuration specifies Go checks in a hosted executor with no deployment context. The API accepts 1 to 4096 plaintext bytes plus a 16-byte authentication tag and TTLs from 60 through 3600 seconds. See SECURITY.md for candidate limits. Tunnels can share a peer address. The readiness probe checks HTTP availability only.

## Private staging

Use a trusted operator workstation with kubectl, Helm, Python cryptography and the Vault CLI. Confirm your context and the internal Vault CA independently. The existing Vault ingress policy must allow TCP 8200 from the betweenus namespace and app.kubernetes.io/name=betweenus pods. The dedicated projected JWT expires in ten minutes. Vault validates it offline against the cluster issuer, public key, subject and audience. This avoids TokenReview privileges but cannot detect early revocation. Update the verification keys during signing key rotation. The app logs in again before its five-minute wrap-only token expires.

In one private terminal forward Vault to loopback. Keep the tunnel open.

```sh
kubectl -n vault port-forward --address 127.0.0.1 pod/vault-0 18200:8200
```

In another private terminal with an already authenticated, authorized operator session, review setup-vault.sh. It creates a dedicated auth mount, role and policy once. Stop if the mount or policy already exists. Never put a Vault operator credential into the app, repository, terminal arguments or CI.

```bash
set -eo pipefail
work=$(mktemp -d)
export VAULT_ADDR=https://127.0.0.1:18200 VAULT_CACERT="$work/ca.crt" PUBLIC_PEM="$work/public.pem"
kubectl -n vault get configmap vault-ca -o jsonpath='{.data.ca\.crt}' > "$VAULT_CACERT"
kubectl get --raw /openid/v1/jwks | python3 public-key.py > "$PUBLIC_PEM"
vault status
bash setup-vault.sh
```

## Promote the reviewed image

The operator runs these commands once in the intended cluster. The Secret contains only the public CA. Keep this dedicated namespace free of other credentials. A Deployment writer can run code as namespace service accounts and mount namespace data.

```bash
kubectl create -f staging/bootstrap.yaml
kubectl -n vault get cm vault-ca -o jsonpath='{.data.ca\.crt}' | kubectl -n betweenus create secret generic vault-ca --from-file=ca.crt=/dev/stdin
```

Trigger main with request_stage=true. This skips publishing and runs tests before manual approval. Review the digest pinned in .circleci/config.yml (image 1.10). Use a project/main-only betweenus-private-stage context with SSH and API-supplied config disabled. Set STAGE_VAULT_URL to the verified internal HTTPS origin. Immediately before approval securely inject STAGE_KUBECONFIG_B64 using a 15-minute TokenRequest for betweenus-deployer and the cluster CA and endpoint only. Remove the variable after execution. Never copy an admin kubeconfig. Helm 4 uses HELM_DRIVER=configmap. The deployer cannot read Secrets through the API or change network policies or RBAC.

```bash
kubectl -n betweenus port-forward --address 127.0.0.1 deployment/betweenus 18088:8080
```

Use an isolated browser with a local-only host override to the loopback TLS proxy for betweenus.uneat.space. Forward to 127.0.0.1 port 18088 using staging/edge.conf and a trusted test certificate. Direct HTTP is rejected. Never send a test link to the public endpoint. Use synthetic messages only. Check explicit reveal, replay and expiry using the simulated test clock. Never share the test URL outside the local test.
