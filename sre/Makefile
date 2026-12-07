VENV    := loadtest/.venv
LOCUST  := $(VENV)/bin/locust
HOST    ?= http://localhost:8080
RESULTS := loadtest/results/$(shell date +%Y%m%d-%H%M%S)

# -- Helper -- 
.PHONY: help
help: 
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

# -- Unit tests --
.PHONY: test
test: 
	cd document-service && go vet ./... && go test -race ./...

# -- Local stack --
.PHONY: up
up: 
	docker compose up -d --build
	@echo "service    http://localhost:8080/1"
	@echo "prometheus http://localhost:9090"
	@echo "grafana    http://localhost:3000"

.PHONY: down
down:
	docker compose down
	
## -- Smoke Test: Send 50 requests and fail on any non-200 or unexpected type--
.PHONY: smoke
smoke: 
	@echo "Running smoke test..."
	@for i in $$(seq 1 50); do \
	  out=$$(curl -s -o /dev/null -w '%{http_code} %{content_type}' $(HOST)/$$i); \
	  case "$$out" in "200 image/png"|"200 application/pdf") ;; \
	  *) echo "FAIL /$$i: $$out"; exit 1;; esac; \
	done; echo "smoke OK: 50/50 valid documents"

$(LOCUST): loadtest/requirements.txt
	python3 -m venv $(VENV)
	$(VENV)/bin/pip install -q -r loadtest/requirements.txt
	@touch $(LOCUST)

# -- Load Test --
.PHONY: load
load: $(LOCUST) ## Headless stepped load test, writes CSV and HTML report
	mkdir -p $(RESULTS)
	$(LOCUST) -f loadtest/locustfile.py --host $(HOST) --headless --processes -1 \
	  --csv $(RESULTS)/stats --csv-full-history --html $(RESULTS)/report.html
	@echo "report: $(RESULTS)/report.html"
	@echo "stats: $(RESULTS)/stats.csv"
	@echo "Load test completed."

.PHONY: load-ui
load-ui: $(LOCUST) ## Locust web UI on http://localhost:8089
	$(LOCUST) -f loadtest/locustfile.py --host $(HOST) --processes -1
