# Private launch review

Keep the default loopback origin and deny ingress. Do not install the edge example or admission resources automatically. Public DNS does not imply launch approval.

## Traffic and storage

Per replica, each fixed minute allows 10 creates and 30 reveals per client, with 30 creates and 90 reveals overall. Boundary bursts and restarts can exceed a sliding-minute rate. Eight shared slots reject excess work with 503. IPv6 clients share a /64. Clients behind NAT share budgets. Keep one replica. No more than 1,800 creates per hour at steady state, before expiry and storage overhead. Raft growth and snapshots require independent disk monitoring. Proposed warning at 70% filesystem use and critical at 85%. At critical, set pauseCreation=true through reviewed Helm promotion, keep reveals available and investigate before resuming. No automatic monitoring is installed.

The edge example assumes a dedicated TLS virtual host with a local upstream. Never send tokens across an untrusted plaintext hop. Require verified transport for remote upstreams. Disable request logging including errors at the outer listener, traces, caches, retries and body capture. Reject unknown hosts. Configure origin https://betweenus.uneat.space and trustedProxy as the single actual adjacent proxy /32 or /128 only after review. Verify forwarded addresses are overwritten. Keep clipboard history and link sharing in mind. Served JavaScript must be trusted.

## Release and recovery

This workflow uses the existing shared deployment-an context only for verified main webhook publication jobs. The context itself is not project-restricted. Keep write access trusted and review CI configuration changes. Manual staging never requests publication credentials. Verify the binary against the independently built and scanned checksum before publishing. Verify the Docker digest, source label and platform before updating both promotion pin and admission allowlist. Binary comparison is not a signed attestation. Require ci/circleci: verify before merging. Keep fork builds disabled.

The admission pair requires operator approval and server validation. It restricts Deployment writes only in betweenus. Keep Pod Security restricted, RBAC minimal and namespace free of unrelated credentials. Test changes in Warn mode before Deny. Review the allowlist before image, origin or rollback changes.

Offline JWT verification cannot detect early revocation. Before signing-key rotation configure both trusted public keys in Vault, verify new projected tokens and remove the old key after overlap and expiry. The bootstrap converter accepts one key only. Recheck subject, issuer, audience and short lease after rotation.

Before enabling audit devices test redaction with synthetic traffic. Restrict access and retention. Encrypt future backups separately. Restore only in isolation, account for historical wrapped data and possible replay, quarantine old links and test recovery before reconnecting. Never promise secure deletion or absolute one-time access across restores.

## Dedicated proxy transport

The opt-in Helm edgeTLS sidecar speaks mutual TLS on 8443. The web process accepts the loopback proxy only. The proxy key is root-only on the proxy VM. The pod mounts only its own transport key, certificate, dedicated public CA and staging/transport.conf from the betweenus-transport Secret on the edge container. No RBAC grant is needed. Deployment writers can indirectly access mounted data, so keep that role temporary and trusted.

The first private link certificates expire 2028-12-26 02:45 UTC. Rotate both before expiry using a fresh dedicated CA, overlapping trust during rotation. The initial signing key was ephemeral. Never reuse the public-facing origin key for this link. Provision the Secret and substitute the proxy source IPv4 into staging/transport.yaml.in before enabling edgeTLS. Confirm the proxy can reach only the mTLS port and confirm the current ready worker after a rollout. The local traffic policy requires a local endpoint.

For rollback, withdraw traffic on the dedicated virtual host first. With HELM_DRIVER=configmap use helm history betweenus -n betweenus and roll back to the last known good revision. Revision 2 is the private-only HTTPS configuration without the transport sidecar. Leave the host closed until mutual TLS and Vault tests pass again.
