.PHONY: help setup dev-api dev-web pair devices revoke revoke-all check-library build-web build test-api test-web test check demo preview clean

# Prefer installed Chrome on macOS. Set PW_CHANNEL= to use Playwright Chromium.
ifneq ($(wildcard /Applications/Google\ Chrome.app),)
PW_CHANNEL ?= chrome
endif

help:
	@echo 'make setup       安装前端依赖'
	@echo 'make dev-api     启动本机 Go API（由维护者执行）'
	@echo 'make dev-web     启动 Vite 前端'
	@echo 'make pair        生成一次性配对码（后端运行中）'
	@echo 'make devices     查看有效设备及最近使用时间'
	@echo 'make revoke ID=… 撤销指定设备'
	@echo 'make revoke-all  撤销全部设备并作废未使用的配对码'
	@echo 'make check-library  只读检查已配置的音乐库（无需启动后端）'
	@echo 'make build-web   类型检查并构建 Vue'
	@echo 'make build       生成 bin/subsonic-car（含前端）'
	@echo 'make test        全部常规测试，可单独运行 test-api 或 test-web'
	@echo 'make demo        打开浏览器慢速演示配对与模拟曲库，保存截图'
	@echo 'make preview     打开临时 HTTPS 真实曲库预览（手动配对和播放）'
	@echo 'make check       常规测试、格式、vet、构建和嵌入资源验证'
	@echo 'make clean       清理可执行文件和前端构建输出'

setup:
	cd web && npm ci

dev-api:
	go run ./cmd/subsonic-car

dev-web:
	cd web && npm run dev

check-library:
	@go run ./cmd/subsonic-car check-library

pair devices:
	@go run ./cmd/subsonic-car $@

revoke:
	@test -n "$$ID" && test "$$ID" != all || { echo '请使用 make revoke ID=设备ID；全部撤销请用 make revoke-all'; exit 1; }
	@go run ./cmd/subsonic-car revoke "$$ID"

revoke-all:
	@go run ./cmd/subsonic-car revoke all

build-web:
	cd web && npm run build

build: build-web
	mkdir -p bin
	go build -trimpath -tags embedui -o bin/subsonic-car ./cmd/subsonic-car

test-api:
	go test ./...

test-web:
	cd web && PW_CHANNEL="$(PW_CHANNEL)" npm test

test: test-api test-web

preview: build-web
	@PW_CHANNEL="$(PW_CHANNEL)" go run -tags embedui ./cmd/preview

demo: build
	SC_DEMO=1 SC_BROWSER_TEST=1 PW_CHANNEL="$(PW_CHANNEL)" go test -v -count=1 -tags embedui -run '^TestBrowserPairing$$' ./cmd/subsonic-car

check: test build
	@files="$$(gofmt -l cmd internal web/*.go)" || exit 1; \
	if [ -n "$$files" ]; then echo "请运行 gofmt: $$files"; exit 1; fi
	go vet ./...
	SC_BROWSER_TEST=1 PW_CHANNEL="$(PW_CHANNEL)" go test -count=1 -tags embedui ./...

clean:
	rm -f bin/subsonic-car
	rm -rf web/dist
