include .env
#====================================================#
#HELPERS
#=====================================================#


## help: print this help message
help:
	@echo 'Usage:'
	@sed -n 's/^##//p' ${MAKEFILE_LIST} | column -t -s ':' |  sed -e 's/^//'

confirm:
	@echo -n 'Are you sure? [y/N] ' && read ans && [ $${ans:-N} = y ]

## postgres: create the postgres container
postgres:
	docker run --name witpeek-postgres -p 5432:5432 -e POSTGRES_USER=witpeek -e POSTGRES_PASSWORD=witpeek1234 -d postgres:17-alpine

## start-docker-container: start the witpeek postgres container
start-docker-container:
	docker run witpeek-postgres

## stop-docker-container: stop the witpeek postgres container
stop-docker-container:
	docker stop witpeek-postgres

## createdb: create the witpeek database
createdb:
	docker exec -it witpeek-postgres createdb -U witpeek -O witpeek witpeek

## dropdb: drop the witpeek database
dropdb:
	docker exec -it witpeek-postgres dropdb witpeek

## new/migration: create a new migration file
new/migration: confirm
	@read -p "Enter migration name: " name; \
	echo "Creating new migration files for $$name..."; \
	migrate create -ext sql -dir internal/db/migrations -seq $$name

## migrate/up: run up migrations
migrate/up: confirm
	@echo 'Running up migrations...'
	migrate -path internal/db/migrations -database ${DB_SOURCE} -verbose up

## migrate/down: run down migrations
migrate/down: confirm
	@echo 'Running down migrations...'
	migrate -path internal/db/migrations -database ${DB_SOURCE} -verbose down

## migrate/force: mark a migration version clean after a failed run (make migrate/force version=N)
migrate/force: confirm
	@test -n "$(version)" || (echo 'usage: make migrate/force version=N' && exit 1)
	migrate -path internal/db/migrations -database ${DB_SOURCE} force $(version)

## migrate/up1: run the next up migration
migrate/up1:
	migrate -path internal/db/migrations -database ${DB_SOURCE} -verbose up 1

## migrate/down1: run down the previous migration 
migrate/down1:
	migrate -path internal/db/migrations -database ${DB_SOURCE} -verbose down 1

##  sqlc: generate SQL code from SQL queries
sqlc:
	sqlc generate

## mock: generate mock implementations of the Store interface
# This target uses the mockgen tool to generate mock implementations of the Store interface.
mock:
	go run go.uber.org/mock/mockgen@v0.6.0 -package mockdb -destination internal/db/mock/store.go github.com/witpeek/internal/db/sqlc Store

## test: run tests
# This target runs all tests in the project with verbose output and coverage.
# It uses the `go test` command with the `-v` flag for verbose output
# and the `-cover` flag to include coverage information.
# It will run tests in all packages recursively from the current directory.
test: 
	go test -v -cover ./...

## docker/compose/up: start the Docker Compose services
# This target starts the Docker Compose services defined in the docker-compose.yml file.
# It uses the `docker compose up` command with the `-d` flag to run the services in detached/background mode
# and the `--build` flag to build images before starting the containers.
# It will also print a message indicating that the services are starting.
docker/compose/up:
	@echo 'Starting Docker Compose...'
	docker compose up -d --build

## docker/compose/down: stop the Docker Compose services
# This target stops the Docker Compose services defined in the docker-compose.yml file.
docker/compose/down:
	@echo 'Stopping Docker Compose...'
	docker compose down

## docker/compose/restart: restart the Docker Compose services
# This target restarts the Docker Compose services defined in the docker-compose.yml file.
docker/compose/restart:
	@echo 'Restarting Docker Compose...'
	docker compose restart

## swagger: regenerate the swagger docs
swagger:
	@echo 'Generating Swagger documentation...'
	@go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/main.go --output ./docs


## run: build (incrementally) and run the api server
run: build
	./bin/api

#================================================================#
#QUALITY CONTROL
#================================================================#

## audit: tidy dependencies, format, vet, and test all code
audit:
	@echo 'Tidying and verifying dependencies...'
	go mod tidy
	go mod verify
	@echo 'Formatting code...'
	go fmt ./...
	@echo 'Vetting code...'
	go vet ./...
	@echo 'Running tests...'
	go test -race -vet=off ./...

#==============================================================#
#BUILD
#==============================================================#

## build: build the api server into ./bin/api
build:
	@echo 'Building the api server...'
	go build -o ./bin/api ./cmd


.PHONY: help confirm postgres start-docker-container stop-docker-container createdb dropdb new/migration migrate/up migrate/down migrate/force migrate/up1 migrate/down1 sqlc test swagger run audit build
.DEFAULT_GOAL := help