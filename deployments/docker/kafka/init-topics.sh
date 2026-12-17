#!/bin/bash
set -e

BOOTSTRAP="kafka:29092"
TOPICS=(
  "order.created"
  "payment.succeeded"
  "payment.failed"
  "product.updated"
)

for topic in "${TOPICS[@]}"; do
  echo "Creating Kafka topic: $topic"
  /opt/kafka/bin/kafka-topics.sh \
    --bootstrap-server "$BOOTSTRAP" \
    --create \
    --if-not-exists \
    --topic "$topic" \
    --partitions 3 \
    --replication-factor 1
done

echo "All Kafka topics are ready:"
/opt/kafka/bin/kafka-topics.sh --bootstrap-server "$BOOTSTRAP" --list
