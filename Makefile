# Makefile for udpPerf

TARGET_NAME = udpPerf
OUTPUT_DIR = output

.PHONY: all build clean

all: build

build:
	mkdir -p $(OUTPUT_DIR)
	go build -o $(OUTPUT_DIR)/$(TARGET_NAME) main.go server.go client.go log.go utils.go tokenbucket.go ratelimit.go

clean:
	rm -rf $(OUTPUT_DIR)