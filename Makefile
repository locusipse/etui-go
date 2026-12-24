.PHONY: check

check:
	@unformatted=$$(gofmt -l . | grep -v "^vendor/" || true); test -z "$$unformatted" || { echo "gofmt: $$unformatted"; exit 1; }
	go vet ./...
	go test -race -count=1 ./...
	go mod verify
