# Auth service

Auth issues JWTs signed with key `auth-signing-2026`.

## Clock skew

If tokens fail with `nbf`, check NTP on the auth pods. Allowed skew is 30 seconds.

## Key rotation

Rotate signing keys by publishing the new JWK, waiting 15 minutes, then retiring the old key.
