# Kafka

The payments topic is `payments.events`.

## Consumer lag

If consumer lag exceeds 100000, scale the `payments-consumer` group and check poison messages on the DLQ `payments.events.dlq`.

## Broker disk

If broker disk is above 85%, increase retention only after capacity review. Do not delete topics.
