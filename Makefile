# =============================================================
# Microservices E-Commerce Platform - Makefile
# =============================================================

.PHONY: build-all test-all docker-build-all docker-push-all \
        k8s-deploy k8s-delete helm-install \
        proto-generate lint clean up down help

# Variables
# The names the Kubernetes files use. To push: make docker-push-all IMAGE_PREFIX=ghcr.io/<you>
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
		cd $$svc && npm ci && npm run build && cd - > /dev/null || exit 1; \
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
		cd $$svc && npm ci && npm test && cd - > /dev/null || exit 1; \
	done

# =============================================================
# Docker
# =============================================================

## docker-build-all: Build all Docker images
docker-build-all:
	@for svc in $(ALL_SERVICES); do \
		echo "$(YELLOW)Building $$svc...$(NC)"; \
		docker build -t $(IMAGE_PREFIX)/$$(basename $$svc):$(IMAGE_TAG) $$svc || exit 1; \
	done

## docker-push-all: Push all Docker images
docker-push-all:
	@for svc in $(ALL_SERVICES); do \
		docker push $(IMAGE_PREFIX)/$$(basename $$svc):$(IMAGE_TAG) || exit 1; \
	done

# =============================================================
# Kubernetes
# =============================================================

## k8s-deploy: Deploy to Kubernetes
k8s-deploy:
	@echo "$(YELLOW)Deploying to Kubernetes...$(NC)"
	kubectl apply -f k8s/base/namespace.yaml
	@kubectl get secret ecommerce-secrets -n $(K8S_NAMESPACE) > /dev/null 2>&1 || kubectl create secret generic ecommerce-secrets \
		-n $(K8S_NAMESPACE) \
		--from-literal=jwt-secret=$$(openssl rand -hex 32) \
		--from-literal=jwt-refresh-secret=$$(openssl rand -hex 32) \
		--from-literal=admin-email=admin@example.com \
		--from-literal=admin-password=$$(openssl rand -hex 12)
	kubectl apply -f k8s/base/postgres.yaml
	kubectl apply -f k8s/base/redis.yaml
	kubectl apply -f k8s/base/rabbitmq.yaml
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
	kubectl delete -f k8s/base/rabbitmq.yaml --ignore-not-found
	kubectl delete -f k8s/base/redis.yaml --ignore-not-found
	kubectl delete -f k8s/base/postgres.yaml --ignore-not-found
	kubectl delete -f k8s/base/namespace.yaml --ignore-not-found
	@echo "$(GREEN)All Kubernetes resources deleted$(NC)"

# =============================================================
# Helm
# =============================================================

## helm-install: Install or upgrade the Helm chart; put secrets in HELM_VALUES
HELM_VALUES ?= values.local.yaml
helm-install:
	helm upgrade --install $(HELM_RELEASE) $(HELM_CHART) \
		--namespace $(K8S_NAMESPACE) --create-namespace \
		--values $(HELM_VALUES) --wait --timeout 5m

# =============================================================
# Protobuf
# =============================================================

## proto-generate: Generate protobuf code (needs protoc, protoc-gen-go, protoc-gen-go-grpc)
MODULE := github.com/kasidit-wansudon/microservices-ecommerce/services

# $(call gen-proto,<service>,<proto name>)
define gen-proto
	@mkdir -p services/$(1)/internal/pb/$(2)pb
	protoc -I proto \
		--go_out=services/$(1)/internal/pb/$(2)pb --go_opt=paths=source_relative \
		"--go_opt=M$(2).proto=$(MODULE)/$(1)/internal/pb/$(2)pb;$(2)pb" \
		--go-grpc_out=services/$(1)/internal/pb/$(2)pb --go-grpc_opt=paths=source_relative \
		"--go-grpc_opt=M$(2).proto=$(MODULE)/$(1)/internal/pb/$(2)pb;$(2)pb" \
		proto/$(2).proto
endef

proto-generate:
	$(call gen-proto,product-service,product)
	$(call gen-proto,payment-service,payment)
	$(call gen-proto,order-service,order)
	$(call gen-proto,order-service,product)
	$(call gen-proto,order-service,payment)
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
		(cd $$svc && go vet ./... && test -z "$$(gofmt -l . | tee /dev/stderr)") || exit 1; \
	done

lint-node:
	@for svc in $(NODE_SERVICES); do \
		echo "$(YELLOW)Checking $$svc...$(NC)"; \
		(cd $$svc && npx tsc --noEmit) || exit 1; \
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
	docker compose up -d --build --wait
	@echo "$(GREEN)All services are up$(NC)"

## down: Stop everything; the databases are kept
down:
	docker compose down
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
