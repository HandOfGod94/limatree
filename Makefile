GO ?= go
BINARY_NAME := limatree
BUILD_DIR := dist
BINARY_PATH := $(BUILD_DIR)/$(BINARY_NAME)

.PHONY: build test fmt vet install

build:
	mkdir -p $(BUILD_DIR)
	$(GO) build -o $(BINARY_PATH) .

test:
	$(GO) test ./...

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

install:
	$(GO) install .
