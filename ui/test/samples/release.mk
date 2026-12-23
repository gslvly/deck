# 编译和发布
APP     := deck
VERSION ?= $(shell git describe --tags)
SOURCES  = $(wildcard cmd/*.go) $(patsubst %.in,%.go,$(TEMPLATES))
FLAGS   += -ldflags "-X main.version=$(VERSION)"

export CGO_ENABLED = 0
include common.mk

ifeq ($(OS),Windows_NT)
  EXT = .exe
else ifdef DEBUG
  FLAGS += -race
endif

define usage
用法：make [build|test]
版本 $(VERSION)
endef

.PHONY: all test

all: build test

build: bin/$(APP)$(EXT)

bin/%$(EXT): $(SOURCES) | bin
	@echo "编译 $@"
	go build $(FLAGS) -o $@ ./cmd/$* \
		&& ls -l $@

test:
	@for d in $$(go list ./...); do go test $$d || exit 1; done
	-ls ${APP}.log
