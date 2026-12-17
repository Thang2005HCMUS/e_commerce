ENV_FILE := --env-file .env
INFRA_COMPOSE := deployments/docker/docker-compose.infra.yml
OBS_COMPOSE := deployments/docker/docker-compose.obs.yml
SERVICES_LOCAL_COMPOSE := deployments/docker/docker-compose.services.local.yml
SERVICES_PROD_COMPOSE := deployments/docker/docker-compose.services.prod.yml
TEST_COMPOSE := deployments/docker/docker-compose.test.yml
MIGRATE_COMPOSE := deployments/docker/docker-compose.migrate.yml

.PHONY: infra-up infra-down obs-up obs-down services-local-up services-local-down services-prod-up services-prod-down test-up test-down all-up all-down \
	migrate-up migrate-user-down migrate-order-down migrate-payment-down migrate-version migrate-test-up migrate-test-down

## Infrastructure (Postgres, Mongo, Redis, Kafka, MinIO, Mailpit, Elasticsearch)
infra-up:
	docker compose $(ENV_FILE) -f $(INFRA_COMPOSE) up -d

infra-down:
	docker compose $(ENV_FILE) -f $(INFRA_COMPOSE) down

## Observability (Prometheus, Grafana, Jaeger, Loki, Promtail)
obs-up:
	docker compose $(ENV_FILE) -f $(INFRA_COMPOSE) -f $(OBS_COMPOSE) up -d prometheus loki promtail jaeger grafana

obs-down:
	docker compose $(ENV_FILE) -f $(OBS_COMPOSE) down

## Core Go Microservices (Local build)
services-local-up:
	docker compose $(ENV_FILE) -f $(INFRA_COMPOSE) -f $(SERVICES_LOCAL_COMPOSE) up -d --build api-gateway user-service product-service order-service payment-service notification-service

services-local-down:
	docker compose $(ENV_FILE) -f $(SERVICES_LOCAL_COMPOSE) down

## Core Go Microservices (Prod images)
services-prod-up:
	docker compose $(ENV_FILE) -f $(INFRA_COMPOSE) -f $(SERVICES_PROD_COMPOSE) up -d api-gateway user-service product-service order-service payment-service notification-service

services-prod-down:
	docker compose $(ENV_FILE) -f $(SERVICES_PROD_COMPOSE) down

## Lightweight Test Infrastructure (tmpfs, isolated ports)
test-up:
	docker compose $(ENV_FILE) -f $(TEST_COMPOSE) up -d

test-down:
	docker compose $(ENV_FILE) -f $(TEST_COMPOSE) down -v

## All (Infra + Obs + Local Services)
all-up:
	docker compose $(ENV_FILE) -f $(INFRA_COMPOSE) -f $(OBS_COMPOSE) -f $(SERVICES_LOCAL_COMPOSE) up -d --build

all-down:
	docker compose $(ENV_FILE) -f $(INFRA_COMPOSE) -f $(OBS_COMPOSE) -f $(SERVICES_LOCAL_COMPOSE) down

## Database Migrations (up / rollback 1 step / check version)
migrate-up:
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-user up
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-order up
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-payment up

migrate-user-down:
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-user down 1

migrate-order-down:
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-order down 1

migrate-payment-down:
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-payment down 1

migrate-version:
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-user version
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-order version
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-payment version

migrate-test-up:
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-test up

migrate-test-down:
	docker compose $(ENV_FILE) -f $(MIGRATE_COMPOSE) run --rm migrate-test down 1
