# Payments API

The payments API serves `POST /charge` and `POST /refund`.

## Deploy

Roll out with a 10% canary. Watch error rate `payments_charge_errors`.

## Rollback

If canary error rate exceeds 2%, roll back to the previous ReplicaSet and disable the new feature flag `payments.v2`.

## Timeouts

The charge handler timeout is 4 seconds. Downstream database timeout is 2 seconds.
