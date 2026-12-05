SHELL := /bin/bash
VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build build-ui build-daemon build-app build-remote run-daemon clean check app dist-mac install uninstall link-cli

build:
	$(MAKE) build-ui
	$(MAKE) build-daemon
	$(MAKE) build-app

build-ui:
	cd frontend && npm install && VERSION=$(VERSION) npm run build

build-daemon:
	./scripts/embed-ui.sh
	mkdir -p build/bin
	go build -ldflags "$(LDFLAGS)" -o build/bin/shikigamid ./cmd/shikigamid
	go build -ldflags "$(LDFLAGS)" -o build/bin/shikigamictl ./cmd/shikigamictl

build-app:
	mkdir -p build/bin app/dist
	test -d frontend/dist || { echo "frontend/dist belum ada; jalankan 'make build-ui' dulu" >&2; exit 1; }
	find app/dist -mindepth 1 ! -name .gitkeep -delete
	cp -R frontend/dist/. app/dist/
	CGO_LDFLAGS="-framework UniformTypeIdentifiers" go build -tags desktop,production -o build/bin/shikigami ./app

# Biner daemon untuk server remote (linux/mac/windows) di build/remote/<os>-<arch>/.
build-remote:
	VERSION=$(VERSION) ./scripts/build-remote.sh

run-daemon: build-daemon
	./build/bin/shikigamid

clean:
	rm -rf build frontend/dist
	find app/dist -mindepth 1 ! -name .gitkeep -delete
	find internal/webui/dist -mindepth 1 ! -name .gitkeep -delete

check:
	go build ./...

app: build
	VERSION=$(VERSION) ./scripts/make-app.sh

# Paket rilis macOS: build/release/Shikigami-<versi>-macos-<arch>.dmg
dist-mac:
	VERSION=$(VERSION) ./scripts/package-macos.sh

install: app
	./scripts/install.sh install

uninstall:
	./scripts/install.sh uninstall

link-cli:
	./scripts/install.sh link-cli
