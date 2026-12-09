server:
	go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen --config=openapi/serverconfig.yaml openapi/openapi.yaml

models:
	go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen --config=openapi/modelsconfig.yaml openapi/openapi.yaml

# Runs go test against a throwaway postgres:17 container on a free local port.
test-db:
	@set -eu; \
	name=vault-test-db-$$(date +%s); \
	docker run -d --rm --name $$name -e POSTGRES_PASSWORD=postgres -p 127.0.0.1::5432 postgres:17 >/dev/null; \
	trap 'docker stop $$name >/dev/null' EXIT; \
	port=$$(docker port $$name 5432/tcp | head -n1 | sed 's/.*://'); \
	url="postgres://postgres:postgres@127.0.0.1:$$port/postgres?sslmode=disable"; \
	until docker exec $$name pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1; do sleep 0.5; done; \
	echo "TEST_DATABASE_URL=$$url"; \
	TEST_DATABASE_URL="$$url" go test -count=1 ./...