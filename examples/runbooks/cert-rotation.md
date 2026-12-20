# Certificate rotation

Edge certificates are issued by the internal ACME directory.

## Renew

Renew when remaining lifetime is under 14 days. Reload nginx with `nginx -s reload` after install.

## Emergency

If a cert is revoked, install the break-glass certificate from the sealed secret `edge-breakglass`.
