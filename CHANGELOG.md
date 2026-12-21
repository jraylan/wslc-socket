# Changelog

## [1.2.2](https://github.com/jraylan/wslc-socket/compare/v1.2.1...v1.2.2) (2026-12-21)


### Bug Fixes

* Docker Engine API compatibility fixes (ping, ports, error status, resource flags) ([#31](https://github.com/jraylan/wslc-socket/issues/31)) ([079ba9a](https://github.com/jraylan/wslc-socket/commit/079ba9a7374d944ed4ac59625895e249d2bba400))

## [1.2.1](https://github.com/jraylan/wslc-socket/compare/v1.2.0...v1.2.1) (2026-12-13)


### Bug Fixes

* follow logs when attaching to a container that has not started ([a75a25a](https://github.com/jraylan/wslc-socket/commit/a75a25a0594678909dc8ffd65fbbe701579288de))
* frame attach output as a multiplexed stream ([f0d5546](https://github.com/jraylan/wslc-socket/commit/f0d55464ee6b6d2256babdf32953e5289c8c7709))
* send container wait headers before the container exits ([bee49f2](https://github.com/jraylan/wslc-socket/commit/bee49f269169157109bbbe07d9811fc7ac6404e7))

## [1.2.0](https://github.com/jraylan/wslc-socket/compare/v1.1.2...v1.2.0) (2026-12-07)


### Features

* add support to compose ([666f422](https://github.com/jraylan/wslc-socket/commit/666f4221be0417f686d12d02f18407e984bbad3a))

## [1.1.2](https://github.com/jraylan/wslc-socket/compare/v1.1.1...v1.1.2) (2026-12-04)


### Bug Fixes

* decode wslc network output as Docker networks ([ecc3ea7](https://github.com/jraylan/wslc-socket/commit/ecc3ea7d201b7224911002b504cf2fd9d9bfc6e9))
* grant the service user access to objects wslc creates ([eedd13f](https://github.com/jraylan/wslc-socket/commit/eedd13f558b233bfe860f5f994aaa0a18212fb6a))
* pass list filters to wslc and refuse container rename ([b47e84a](https://github.com/jraylan/wslc-socket/commit/b47e84a5f3fd508913d0d03c47c51256a28e87a9))
* report image sizes and answer /system/df in the current API shape ([7d8229f](https://github.com/jraylan/wslc-socket/commit/7d8229f1afd0787bddb5b4fb138e417def8d77c0))

## [1.1.1](https://github.com/jraylan/wslc-socket/compare/v1.1.0...v1.1.1) (2026-12-04)


### Bug Fixes

* report wslc version and build info in /version ([f48947d](https://github.com/jraylan/wslc-socket/commit/f48947df6521e60102f93d83bd7206ac48b132ca))

## [1.1.0](https://github.com/jraylan/wslc-socket/compare/v1.0.0...v1.1.0) (2026-12-04)


### Features

* run as a Windows service ([068313c](https://github.com/jraylan/wslc-socket/commit/068313caed34230e35990da7ee4cf46ab98739b4))

## 1.0.0 (2026-12-04)


### Features

* initial release ([e98ef3e](https://github.com/jraylan/wslc-socket/commit/e98ef3e419383c14cf9a631d8ec9ea31bf620c1f))
