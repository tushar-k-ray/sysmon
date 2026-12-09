.PHONY: build run test vet clean

BINARY := bin/sysmon

build:
	go build -o $(BINARY) ./cmd/sysmon

run: build
	./$(BINARY)

test:
	go test -v -race ./internal/proc/...

vet:
	go vet ./internal/proc/...

clean:
	rm -rf bin
