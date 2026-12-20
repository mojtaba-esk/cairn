# Billing jobs

The invoice closer runs at 02:00 UTC.

## Missed run

If the closer missed a run, execute `billing close-day --date`. Do not rerun a successful close.

## Duplicate invoices

If duplicate invoices appear, freeze the closer and reconcile against ledger table `billing_ledger`.
