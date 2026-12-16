INFRA_COMPOSE := deployments/docker/docker-compose.infra.yml
OBS_COMPOSE := deployments/docker/docker-compose.obs.yml
SERVICES_COMPOSE := deployments/docker/docker-compose.services.yml
TEST_COMPOSE := deployments/docker/docker-compose.test.yml
MIGRATE_COMPOSE := deployments/docker/docker-compose.migrate.yml

.PHONY: infra-up infra-down obs-up obs-down services-up services-down test-up test-down all-up all-down \
	migrate-up migrate-user-down migrate-order-down migrate-payment-down migrate-version

## Infrastructure (Postgres, Mongo, Redis, Kafka, MinIO, Mailpit)
infra-up:
	docker compose -f $(INFRA_COMPOSE) up -d

infra-down:
	docker compose -f $(INFRA_COMPOSE) down

## Observability (Prometheus, Grafana, Jaeger, Loki, Promtail)
obs-up:
	docker compose -f $(INFRA_COMPOSE) -f $(OBS_COMPOSE) up -d prometheus loki promtail jaeger grafana

obs-down:
	docker compose -f $(OBS_COMPOSE) down

## Core Go Microservices
services-up:
	docker compose -f $(INFRA_COMPOSE) -f $(SERVICES_COMPOSE) up -d --build api-gateway user-service product-service order-service payment-service notification-service

services-down:
	docker compose -f $(SERVICES_COMPOSE) down

## Lightweight Test Infrastructure (tmpfs, isolated ports)
test-up:
	docker compose -f $(TEST_COMPOSE) up -d

test-down:
	docker compose -f $(TEST_COMPOSE) down -v

## All (Infra + Obs + Services)
all-up:
	docker compose -f $(INFRA_COMPOSE) -f $(OBS_COMPOSE) -f $(SERVICES_COMPOSE) up -d --build

all-down:
	docker compose -f $(INFRA_COMPOSE) -f $(OBS_COMPOSE) -f $(SERVICES_COMPOSE) down

## Database Migrations (up / rollback 1 step / check version)
migrate-up:
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-user up
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-order up
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-payment up

migrate-user-down:
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-user down 1

migrate-order-down:
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-order down 1

migrate-payment-down:
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-payment down 1

migrate-version:
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-user version
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-order version
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-payment version

migrate-test-up:
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-test up

migrate-test-down:
	docker compose -f $(MIGRATE_COMPOSE) run --rm migrate-test down 1
