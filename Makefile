export GO111MODULE=on

# defaults
OS=$(shell go env GOOS)## Target OS
ARCH=$(shell go env GOARCH)## Target architecture
BIN=./bin## Binary location

# env
GOOS=GOOS=$(OS)
GOARCH=GOARCH=$(ARCH)
CGO=CGO_ENABLED=0
ENV=env $(GOOS) $(GOARCH) $(CGO)

# gobuild
GOCMD=go
GOBUILD=$(GOCMD) build

# flags with no arguments
NOARGFLAGS=-trimpath

# output extension
ifeq ($(OS), windows)
    EXT=.exe
else
    EXT=
endif

OUTPUT=$(BIN)/$@_$(OS)_$(ARCH)$(EXT)## Output location

# ld flags
LDFLAGS=-s -w

.PHONY: all full agent raido clean proto_update proto_gen proto_lint help
.DEFAULT_GOAL := help

## agent: Build binary of agent for the specified OS and architecture 
agent:
	$(ENV) $(GOBUILD) $(NOARGFLAGS) -o $(OUTPUT) -ldflags "$(LDFLAGS)" ./cmd/agent

## raido: Build binary of raido for the specified OS and architecture
raido:
	$(ENV) $(GOBUILD) $(NOARGFLAGS) -o $(OUTPUT) -ldflags "$(LDFLAGS)" ./cmd/raido

## full: Build binary of agent and raido for the specified OS and architecture 
full: | agent raido

## all: Build binaries for every OS/ARCH pair listed in the Makefile
all: 
	$(MAKE) agent OS=windows ARCH=amd64
	$(MAKE) agent OS=darwin ARCH=amd64
	$(MAKE) full OS=linux ARCH=amd64

## clean: Remove all binaries
clean:
	rm -vf $(BIN)/*

## proto_update: Update proto files
proto_update:
	buf dep update ./proto

## proto_gen: Generate proto files
proto_gen:
	buf generate ./proto

## proto_lint: Lint proto files
proto_lint:
	buf lint ./proto

# reference:  https://marmelab.com/blog/2016/02/29/auto-documented-makefile.html
## help: Print this message
help:
	@echo "Raido Makefile"
	@echo ""
	@echo "Targets:"
	@grep -E '^## [a-zA-Z_-]+: .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ": |## "}; {printf "  %-30s %s\n", $$2, $$3}'
	@echo ""
	@echo "Variables (KEY=DEFAULT):"
	@grep -E '^[a-zA-Z_-]+=.+?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = "## "}; {printf "  %-30s %s\n", $$1, $$2}'

.PHONY: update-deps
## update-deps: Refresh dependencies and check the resulting module graph
update-deps:
	$(GOCMD) get -u -t ./... gvisor.dev/gvisor@go
	$(GOCMD) mod tidy
	$(GOCMD) mod verify
	$(GOCMD) test -race ./...

.PHONY: compose-test
## compose-test: Start the Docker lab and measure TCP and UDP through its tunnel
compose-test:
	docker compose up -d --build --wait --wait-timeout 90
	docker compose exec -T user ip -4 route get 10.2.0.4 | grep -E ' dev raido[0-9]+ '
	docker compose exec -T user curl --noproxy '*' -fsS --max-time 5 http://10.2.0.4/ | grep -Fx 'Raido private test target'
	docker compose exec -T user iperf3 -c 10.2.0.4 -t 5 -i 0
	docker compose exec -T user iperf3 -c 10.2.0.4 -t 5 -i 0 -R
	docker compose exec -T user iperf3 -c 10.2.0.4 -u -b 10M -l 1200 -t 5 -i 0

.PHONY: compose-wan-test
## compose-wan-test: Compare direct and tunneled TCP with simulated delay and loss
compose-wan-test:
	docker compose up -d --build --wait --wait-timeout 90
	sh examples/compose/wan-test.sh
