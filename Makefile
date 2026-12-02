GO        ?= go
PKG       ?= ./...
BENCH     ?= .
COUNT     ?= 10
BENCHTIME ?= 1s
BENCHDIR  ?= .bench
BENCHSTAT ?= $(GO) run golang.org/x/perf/cmd/benchstat@latest

.PHONY: help all test test-short race cover bench bench-old bench-new bench-compare bench-report vet fmt lint check clean

.DEFAULT_GOAL := help

help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_ -]+:.*## / {printf "  \033[36m%-28s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

all: check ## Alias for check

test: ## Run all tests
	$(GO) test $(PKG)

test-short: ## Run tests with -short (fewer random seeds)
	$(GO) test -short $(PKG)

race: ## Run short tests with -race
	$(GO) test -race -short $(PKG)

cover: ## Write coverage.out and print total coverage
	$(GO) test -coverprofile=coverage.out $(PKG)
	$(GO) tool cover -func=coverage.out | tail -1

bench: ## Run benchmarks (BENCH=regex BENCHTIME=1s)
	$(GO) test -run='^$$' -bench='$(BENCH)' -benchmem -benchtime=$(BENCHTIME) $(PKG)

# Baseline/compare workflow: `make bench-old` on master, `make bench-new` on the branch, then `make bench-compare`.
bench-old bench-new: ## Save benchmark results to .bench/{old,new}.txt (COUNT=10)
	@mkdir -p $(BENCHDIR)
	$(GO) test -run='^$$' -bench='$(BENCH)' -benchmem -benchtime=$(BENCHTIME) -count=$(COUNT) $(PKG) | tee $(BENCHDIR)/$(@:bench-%=%).txt

bench-compare: ## Compare old vs new with benchstat
	$(BENCHSTAT) $(BENCHDIR)/old.txt $(BENCHDIR)/new.txt

# Each row is a scenario; columns are copier and copier with DeepCopy, each compared with the
# encoding/json Marshal+Unmarshal round trip (always a deep copy).
bench-report: ## Benchmark copier vs json Marshal/Unmarshal, write .bench/report.txt (COUNT=10)
	@mkdir -p $(BENCHDIR)
	$(GO) test -run='^$$' -bench='^BenchmarkCompare$$' -benchmem -benchtime=$(BENCHTIME) -count=$(COUNT) . > $(BENCHDIR)/compare.txt
	$(BENCHSTAT) -row /scenario -col '/impl@(json copier copier-deep)' $(BENCHDIR)/compare.txt | tee $(BENCHDIR)/report.txt

vet: ## Run go vet
	$(GO) vet $(PKG)

fmt: ## gofmt -w all files
	gofmt -l -w .

lint: ## Run golangci-lint
	golangci-lint run $(PKG)

check: vet test race ## vet + test + race

clean: ## Remove coverage and benchmark outputs
	rm -rf coverage.out $(BENCHDIR)
