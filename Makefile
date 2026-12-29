.PHONY: build run test vet clean

BINARY := bin/sysmon

build:
	go build -o $(BINARY) ./cmd/sysmon

run: build
	./$(BINARY)

test:
	go test -v -race ./...

vet:
	go vet ./...

clean:
	rm -rf bin
