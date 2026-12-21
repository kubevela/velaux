include makefiles/const.mk
include makefiles/build.mk

all: docker-build

.PHONY: golangci
golangci:
ifeq ($(shell $(GLOBAL_GOLANGCILINT) version --short), $(GOLANGCILINT_VERSION))
	@$(OK) golangci-lint is already installed
GOLANGCILINT=$(GLOBAL_GOLANGCILINT)
else ifeq ($(shell $(GOBIN_GOLANGCILINT) version --short), $(GOLANGCILINT_VERSION))
	@$(OK) golangci-lint is already installed
GOLANGCILINT=$(GOBIN_GOLANGCILINT)
else
	@{ \
	set -e ;\
	echo 'installing golangci-lint-$(GOLANGCILINT_VERSION)' ;\
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCILINT_VERSION) ;\
	echo 'Successfully installed' ;\
	}
GOLANGCILINT=$(GOBIN)/golangci-lint
endif

.PHONY: staticchecktool
staticchecktool:
ifeq (, $(shell which staticcheck))
	@{ \
	set -e ;\
	echo 'installing honnef.co/go/tools/cmd/staticcheck ' ;\
	go install honnef.co/go/tools/cmd/staticcheck@v0.8.2 ;\
	}
STATICCHECK=$(GOBIN)/staticcheck
else
STATICCHECK=$(shell which staticcheck)
endif

.PHONY: goimports
goimports:
ifeq (, $(shell which goimports))
	@{ \
	set -e ;\
	go install golang.org/x/tools/cmd/goimports@6546d82b229aa5bd9ebcc38b09587462e34b48b6 ;\
	}
GOIMPORTS=$(GOBIN)/goimports
else
GOIMPORTS=$(shell which goimports)
endif

.PHONY: e2e-setup-core
e2e-setup-core: install-vela install-core install-addon

.PHONY: install-vela
install-vela: 
	curl -fsSl https://kubevela.io/script/install.sh | bash -s v1.12.0
install-core:
	vela install -v v1.12.0 -y
install-addon:
	vela addon enable fluxcd
	# --version pins the addon package the vela CLI can install; the version parameter is the controller image tag.
	vela addon enable vela-workflow --version=0.7.2 version="0.6.0" --override-definitions
	kubectl wait --for=condition=Ready pod -l app=source-controller -n flux-system --timeout=600s
	kubectl wait --for=condition=Ready pod -l app=helm-controller -n flux-system --timeout=600s
	kubectl wait --for=condition=Ready pod -l app.kubernetes.io/name=vela-workflow -n vela-system --timeout=600s

start-addon-mock-server:
	go run ./e2e-test/addon &

load-image:
	k3d image import oamdev/velaux:latest || { echo >&2 "kind not installed or error loading image: $(VELA_CORE_TEST_IMAGE)"; exit 1; }

enable-addon-no-replicas:
	vela addon enable ./addon replicas=0

enable-addon:
	vela addon enable ./addon

E2E_SERVER_TEST_BIN ?= $(CURDIR)/bin/e2e-server.test

.PHONY: e2e-server-test
e2e-server-test: e2e-server-test-build e2e-server-test-run

# e2e-server-test-build compiles the e2e suite on its own, so CI can build it while the clusters start.
.PHONY: e2e-server-test-build
e2e-server-test-build:
	go test -c -coverpkg=./... -o $(E2E_SERVER_TEST_BIN) ./e2e-test

.PHONY: e2e-server-test-run
e2e-server-test-run:
	cd e2e-test && $(E2E_SERVER_TEST_BIN) -test.v -test.timeout=10m -test.coverprofile=/tmp/e2e_apiserver_test.out
	@$(OK) tests pass

# The chart against the velaux and velaux-portal addons, from a kubevela/catalog checkout.
VELAUX_ADDONS_DIR ?= ../catalog/addons
test-chart-parity:
	VELAUX_ADDONS_DIR=$(abspath $(VELAUX_ADDONS_DIR)) go test ./pkg/chart/ -run TestTheChartInstallsWhatTheAddonsDo -count=1 -v

# NOTE:: use this for local testing if on Mac because of gomonkey package issues
unit-test-server-local:
	go test -gcflags=all=-l -coverprofile=coverage.txt $(shell go list ./pkg/... ./cmd/...)

unit-test-server-ci:
	@$(INFO) Running server unit tests
	go test -gcflags=all=-l -coverprofile=coverage.txt $$(go list ./pkg/... ./cmd/...)
	@$(OK) Server unit tests completed
# Test database management
.PHONY: test-db-up
test-db-up:
	@$(INFO) Starting test databases with docker-compose
	docker-compose -f docker-compose.test.yml up -d
	@$(INFO) Waiting for databases to be ready...
	@sleep 5
	@docker-compose -f docker-compose.test.yml ps
	@$(OK) Test databases are running

.PHONY: test-db-down
test-db-down:
	@$(INFO) Stopping test databases
	docker-compose -f docker-compose.test.yml down -v
	@$(OK) Test databases stopped

.PHONY: test-db-logs
test-db-logs:
	docker-compose -f docker-compose.test.yml logs -f

setup-test-server:
	curl -L -o kubebuilder https://go.kubebuilder.io/dl/latest/$(shell go env GOOS)/$(shell go env GOARCH)
	chmod +x kubebuilder
	sudo mv kubebuilder /usr/local/bin/
	go install sigs.k8s.io/controller-runtime/tools/setup-envtest@latest
	${eval OUTPUT = $(shell ${GOBIN}/setup-envtest --bin-dir /tmp use)}
	${eval BIN_PATH=$(lastword $(subst Path:, ,${OUTPUT}))}
	sudo mkdir -p /usr/local/kubebuilder/bin
	sudo mv ${BIN_PATH}/* /usr/local/kubebuilder/bin

build-swagger:
	go run ./cmd/server/main.go build-swagger ./docs/apidoc/swagger.json

lint: golangci
	@$(INFO) lint
	@$(GOLANGCILINT) run --timeout 5m

vet:
	@$(INFO) go vet
	@go vet $(shell go list ./...)

fmt: goimports
	go fmt ./...
	$(GOIMPORTS) -local github.com/kubevela/velaux -w $$(go list -f {{.Dir}} ./...)

staticcheck: staticchecktool
	@$(INFO) staticcheck
	@$(STATICCHECK) $(shell go list ./...)
mod:
	go mod tidy
reviewable: mod fmt vet staticcheck lint

# Execute auto-gen code commands and ensure branch is clean.
check-diff: reviewable
	git --no-pager diff
	git diff --quiet || ($(ERR) please run 'make reviewable' to include all changes && false)
	@$(OK) branch is clean

run-server:
	go run ./cmd/server/main.go

build-ui:
	@$(INFO) Building UI
	yarn build

build-test-image: build-ui
	@$(INFO) Building image
	docker build -t velaux:latest -f Dockerfile.local .