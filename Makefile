.PHONY: demo test race vet cover all

all: vet test

demo:            ## seed 2 users, 4 services, print invoices
	go run ./cmd/demo

test:            ## full test suite
	go test ./...

race:            ## concurrency safety
	go test -race ./...

vet:             ## static checks
	go vet ./...

cover:           ## coverage summary
	go test -cover ./...
