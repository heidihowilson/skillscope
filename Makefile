.PHONY: all build test demo demo-cast install clean

all: build

build:
	go build -o bin/skillscope ./cmd/skillscope

test:
	go test -race -count=1 ./...

install:
	go install ./cmd/skillscope

# Boot the TUI pointed at testdata/.
demo: build
	./bin/skillscope --demo-home $(CURDIR)/testdata/home --demo-repo $(CURDIR)/testdata/project

# Regenerate the asciinema cast in docs/assets/demo.cast. Drives skillscope
# via tmux with a scripted keystroke sequence (matrix → tree → diff →
# preview → scroll → search) and synthesises a cast file from frame
# captures. Needs tmux + python3 on PATH.
demo-cast: build
	@command -v tmux >/dev/null || { echo "tmux required"; exit 1; }
	@command -v python3 >/dev/null || { echo "python3 required"; exit 1; }
	./scripts/record-cast.py

clean:
	rm -rf bin/
