# =============================================================
# Microservices E-Commerce Platform - Makefile
# =============================================================

.PHONY: build-all test-all docker-build-all docker-push-all \
        k8s-deploy k8s-delete helm-install helm-upgrade \
        proto-generate lint clean up down help

# Variables
DOCKER_REGISTRY ?= ghcr.io
IMAGE_PREFIX ?= ecommerce
IMAGE_TAG ?= latest
K8S_NAMESPACE ?= ecommerce
HELM_RELEASE ?= ecommerce
HELM_CHART ?= ./k8s/helm

GO_SERVICES := api-gateway services/product-service services/order-service services/payment-service
NODE_SERVICES := services/user-service services/notification-service
ALL_SERVICES := $(GO_SERVICES) $(NODE_SERVICES)

# Colors for terminal output
GREEN := \033[0;32m
YELLOW := \033[0;33m
RED := \033[0;31m
NC := \033[0m

# =============================================================
# Build
# =============================================================

## build-all: Build all services
build-all: build-go build-node
	@echo "$(GREEN)All services built successfully$(NC)"

build-go:
	@for svc in $(GO_SERVICES); do \
		echo "$(YELLOW)Building $$svc...$(NC)"; \
		cd $$svc && go build -o bin/server ./cmd/... && cd - > /dev/null || exit 1; \
	done

build-node:
	@for svc in $(NODE_SERVICES); do \
		echo "$(YELLOW)Building $$svc...$(NC)"; \
		cd $$svc && npm run build && cd - > /dev/null || exit 1; \
	done

# =============================================================
# Test
# =============================================================

## test-all: Test all services
test-all: test-go test-node
	@echo "$(GREEN)All tests passed$(NC)"

test-go:
	@for svc in $(GO_SERVICES); do \
		echo "$(YELLOW)Testing $$svc...$(NC)"; \
		cd $$svc && go test -v -race ./... && cd - > /dev/null || exit 1; \
	done

test-node:
	@for svc in $(NODE_SERVICES); do \
		echo "$(YELLOW)Testing $$svc...$(NC)"; \
		cd $$svc && npm test && cd - > /dev/null || exit 1; \
	done

# =============================================================
# Docker
# =============================================================

## docker-build-all: Build all Docker images
docker-build-all:
	@echo "$(YELLOW)Building Docker images...$(NC)"
	docker build -t $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/api-gateway:$(IMAGE_TAG) ./api-gateway
	docker build -t $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/product-service:$(IMAGE_TAG) ./services/product-service
	docker build -t $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/order-service:$(IMAGE_TAG) ./services/order-service
	docker build -t $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/payment-service:$(IMAGE_TAG) ./services/payment-service
	docker build -t $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/user-service:$(IMAGE_TAG) ./services/user-service
	docker build -t $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/notification-service:$(IMAGE_TAG) ./services/notification-service
	@echo "$(GREEN)All Docker images built successfully$(NC)"

## docker-push-all: Push all Docker images
docker-push-all:
	@echo "$(YELLOW)Pushing Docker images...$(NC)"
	docker push $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/api-gateway:$(IMAGE_TAG)
	docker push $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/product-service:$(IMAGE_TAG)
	docker push $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/order-service:$(IMAGE_TAG)
	docker push $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/payment-service:$(IMAGE_TAG)
	docker push $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/user-service:$(IMAGE_TAG)
	docker push $(DOCKER_REGISTRY)/$(IMAGE_PREFIX)/notification-service:$(IMAGE_TAG)
	@echo "$(GREEN)All Docker images pushed successfully$(NC)"

# =============================================================
# Kubernetes
# =============================================================

## k8s-deploy: Deploy to Kubernetes
k8s-deploy:
	@echo "$(YELLOW)Deploying to Kubernetes...$(NC)"
	kubectl apply -f k8s/base/namespace.yaml
	kubectl apply -f k8s/base/postgres.yaml
	kubectl apply -f k8s/base/redis.yaml
	kubectl apply -f k8s/base/rabbitmq.yaml
	kubectl apply -f k8s/base/elasticsearch.yaml
	@echo "$(YELLOW)Waiting for infrastructure to be ready...$(NC)"
	kubectl wait --for=condition=ready pod -l app=postgres -n $(K8S_NAMESPACE) --timeout=120s || true
	kubectl wait --for=condition=ready pod -l app=redis -n $(K8S_NAMESPACE) --timeout=60s || true
	kubectl wait --for=condition=ready pod -l app=rabbitmq -n $(K8S_NAMESPACE) --timeout=120s || true
	kubectl apply -f k8s/base/product-service.yaml
	kubectl apply -f k8s/base/order-service.yaml
	kubectl apply -f k8s/base/payment-service.yaml
	kubectl apply -f k8s/base/user-service.yaml
	kubectl apply -f k8s/base/notification-service.yaml
	kubectl apply -f k8s/base/api-gateway.yaml
	kubectl apply -f k8s/base/ingress.yaml
	@echo "$(GREEN)Deployment complete$(NC)"

## k8s-delete: Delete from Kubernetes
k8s-delete:
	@echo "$(RED)Deleting Kubernetes resources...$(NC)"
	kubectl delete -f k8s/base/ingress.yaml --ignore-not-found
	kubectl delete -f k8s/base/api-gateway.yaml --ignore-not-found
	kubectl delete -f k8s/base/notification-service.yaml --ignore-not-found
	kubectl delete -f k8s/base/user-service.yaml --ignore-not-found
	kubectl delete -f k8s/base/payment-service.yaml --ignore-not-found
	kubectl delete -f k8s/base/order-service.yaml --ignore-not-found
	kubectl delete -f k8s/base/product-service.yaml --ignore-not-found
	kubectl delete -f k8s/base/elasticsearch.yaml --ignore-not-found
	kubectl delete -f k8s/base/rabbitmq.yaml --ignore-not-found
	kubectl delete -f k8s/base/redis.yaml --ignore-not-found
	kubectl delete -f k8s/base/postgres.yaml --ignore-not-found
	kubectl delete -f k8s/base/namespace.yaml --ignore-not-found
	@echo "$(GREEN)All Kubernetes resources deleted$(NC)"

# =============================================================
# Helm
# =============================================================

## helm-install: Install Helm chart
helm-install:
	@echo "$(YELLOW)Installing Helm chart...$(NC)"
	helm install $(HELM_RELEASE) $(HELM_CHART) \
		--namespace $(K8S_NAMESPACE) \
		--create-namespace \
		--wait --timeout 5m
	@echo "$(GREEN)Helm chart installed successfully$(NC)"

## helm-upgrade: Upgrade Helm chart
helm-upgrade:
	@echo "$(YELLOW)Upgrading Helm chart...$(NC)"
	helm upgrade $(HELM_RELEASE) $(HELM_CHART) \
		--namespace $(K8S_NAMESPACE) \
		--wait --timeout 5m
	@echo "$(GREEN)Helm chart upgraded successfully$(NC)"

# =============================================================
# Protobuf
# =============================================================

## proto-generate: Generate protobuf code
proto-generate:
	@echo "$(YELLOW)Generating protobuf code...$(NC)"
	@for proto_file in proto/*.proto; do \
		echo "Generating code for $$proto_file"; \
		protoc --go_out=. --go_opt=paths=source_relative \
			--go-grpc_out=. --go-grpc_opt=paths=source_relative \
			$$proto_file; \
	done
	@echo "$(GREEN)Protobuf generation complete$(NC)"

# =============================================================
# Lint
# =============================================================

## lint: Lint all code
lint: lint-go lint-node
	@echo "$(GREEN)All linting passed$(NC)"

lint-go:
	@for svc in $(GO_SERVICES); do \
		echo "$(YELLOW)Linting $$svc...$(NC)"; \
		cd $$svc && golangci-lint run ./... && cd - > /dev/null || exit 1; \
	done

lint-node:
	@for svc in $(NODE_SERVICES); do \
		echo "$(YELLOW)Linting $$svc...$(NC)"; \
		cd $$svc && npx eslint . --ext .ts,.js && cd - > /dev/null || exit 1; \
	done

# =============================================================
# Clean
# =============================================================

## clean: Clean build artifacts
clean:
	@echo "$(YELLOW)Cleaning build artifacts...$(NC)"
	@for svc in $(GO_SERVICES); do \
		rm -rf $$svc/bin; \
	done
	@for svc in $(NODE_SERVICES); do \
		rm -rf $$svc/dist $$svc/node_modules; \
	done
	@echo "$(GREEN)Clean complete$(NC)"

# =============================================================
# Docker Compose
# =============================================================

## up: docker-compose up
up:
	docker compose up -d --build
	@echo "$(GREEN)All services are up$(NC)"

## down: docker-compose down
down:
	docker compose down -v
	@echo "$(GREEN)All services are down$(NC)"

# =============================================================
# Help
# =============================================================

## help: Show this help message
help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## /  /' | sort
