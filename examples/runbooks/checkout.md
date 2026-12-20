# Checkout

Checkout depends on payments, inventory, and tax.

## Stuck carts

If carts stay in `pending_payment`, inspect the payments webhook queue `checkout.webhooks`.

## Inventory lock

Release a stuck inventory lock with `inventory unlock --cart`. Do not delete the cart row.
