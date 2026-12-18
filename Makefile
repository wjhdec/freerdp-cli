SHELL := /bin/bash
.DEFAULT_GOAL := help

APP_NAME := freerdp-cli
GO       ?= go
MYGO     ?= $(GO) tool mygo

# 同一提交可能有多个标签，CI 优先使用本次推送的标签。
GIT_VERSION := $(shell (if [ "$$GITHUB_REF_TYPE" = tag ]; then printf '%s\n' "$$GITHUB_REF_NAME"; else git describe --tags --exact-match HEAD 2>/dev/null; fi) | grep -E '^v?[0-9]+[.][0-9]+[.][0-9]+(-[0-9A-Za-z.-]+)?([+][0-9A-Za-z.-]+)?$$')
GIT_COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null)
BUILD = $(MYGO) build $(if $(GIT_VERSION),-version $(GIT_VERSION))
ifneq ($(GIT_COMMIT),)
export MYGO_LDFLAGS += -X main.gitCommit=$(GIT_COMMIT)
endif

# 交叉编译目标
LINUX_PLATFORMS   ?= linux/amd64
WINDOWS_PLATFORMS ?= windows/amd64
DARWIN_PLATFORMS  ?= darwin/universal
ALL_PLATFORMS     ?= $(LINUX_PLATFORMS),$(WINDOWS_PLATFORMS),$(DARWIN_PLATFORMS)

.PHONY: help deps install dev build package \
        build-linux build-linux-arm64 build-windows build-windows-arm64 \
        build-darwin package-windows package-darwin build-all \
        test lint fmt clean distclean doctor version

help: ## 显示可用目标
	@echo "$(APP_NAME) — 常用目标："
	@awk 'BEGIN {FS = ":.*##"; printf "\n"} /^[a-zA-Z_0-9-]+:.*##/ {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST) || true

deps: ## 下载 Go 依赖
	$(GO) mod download

install: deps ## deps 的别名

dev: ## 开发模式（Go 改动自动重启）
	$(MYGO) dev

build: ## 构建并打包当前平台的桌面应用（产物 build/）
	$(BUILD)

package: build ## build 的别名

build-linux: ## 交叉编译 Linux amd64（可执行文件 + deb + tar.gz + PKGBUILD）
	$(BUILD) -platform $(LINUX_PLATFORMS)

build-linux-arm64: ## 交叉编译 Linux arm64
	$(BUILD) -platform linux/arm64

build-windows: ## 交叉编译 Windows amd64（.exe；有 makensis 时附带安装包）
	$(BUILD) -platform $(WINDOWS_PLATFORMS)

build-windows-arm64: ## 交叉编译 Windows arm64
	$(BUILD) -platform windows/arm64

build-darwin: ## 交叉编译 macOS universal .app（跳过 dmg）
	$(BUILD) -platform $(DARWIN_PLATFORMS) -skip-dmg

package-windows: ## Windows 安装包（需 makensis；无则只产出 .exe）
	$(BUILD) -platform $(WINDOWS_PLATFORMS)

package-darwin: ## macOS .app + .dmg（dmg 需在 macOS 上构建）
	$(BUILD) -platform $(DARWIN_PLATFORMS)

build-all: ## 一次构建 Linux + Windows + macOS（跳过 dmg；Windows 安装包视 makensis 而定）
	$(BUILD) -platform $(ALL_PLATFORMS) -skip-dmg

test: ## Go 单元测试（config/store/secret/proxy/rdp/api/desktop）
	$(GO) test ./...

lint: ## golangci-lint
	golangci-lint run ./...

fmt: ## 格式化 Go 代码
	gofmt -w main.go internal

clean: ## 清理编译产物与中间产物
	@echo "清理构建产物…"
	rm -rf build .mygo coverage.out coverage.html
	@echo "完成。build/、.mygo/ 已删除"

distclean: clean ## 与 clean 相同（原生 UI 没有前端依赖）

doctor: ## 检查开发环境（Go、GTK 4、FreeRDP、makensis）
	$(MYGO) doctor
	@echo
	@echo "FreeRDP:"
	@command -v xfreerdp3 || command -v sdl-freerdp3 || command -v wlfreerdp3 || \
		command -v xfreerdp || command -v sdl-freerdp || command -v wlfreerdp || \
		echo "  未检测到 FreeRDP"

version: ## 打印工具链版本
	@echo "git:     $(GIT_VERSION) $(GIT_COMMIT)"
	@echo "go:      $$($(GO) version)"
	@echo "mygo:    $$($(MYGO) version 2>&1 | head -1 || echo '未安装')"
	@echo "freeRDP: $$(p=$$(command -v xfreerdp3 || command -v sdl-freerdp3 || command -v wlfreerdp3 || command -v xfreerdp || command -v sdl-freerdp || command -v wlfreerdp || true); if [ -n "$$p" ]; then "$$p" --version 2>/dev/null | grep -i freerdp | head -1; else echo '未安装'; fi)"
