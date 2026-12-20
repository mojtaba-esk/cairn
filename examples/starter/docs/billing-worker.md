# Billing worker

The billing worker is `billing-worker-1`.

## Restart

To restart the billing worker:

1. Drain in-flight invoices.
2. Run `systemctl restart billing-worker`.
3. Confirm `/healthz` returns 200.

Do not delete the invoice queue during a restart.
