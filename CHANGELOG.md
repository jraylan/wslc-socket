# Changelog

## [1.3.0](https://github.com/jraylan/wslc-socket/compare/v1.2.1...v1.3.0) (2026-12-27)


### Features

* add opt-in host-side Testcontainers session reaper (-reap-testcontainers) ([b3d0d63](https://github.com/jraylan/wslc-socket/commit/b3d0d63463e9ed3a5176de74583fe08a5fdd3472))
* add opt-in Testcontainers session reaper behind -reap-testcontainers ([669a492](https://github.com/jraylan/wslc-socket/commit/669a492d9f46b94d59785d7b8355148a2f348445)), refs [#18](https://github.com/jraylan/wslc-socket/issues/18)


### Bug Fixes

* container IDs, create metadata, auto-remove, and inspect normalization ([2f6e3ee](https://github.com/jraylan/wslc-socket/commit/2f6e3ee9ca19ee29a79daff9de0991bc10978df7))
* Docker Engine API compatibility fixes (ping, ports, error status, resource flags) ([#31](https://github.com/jraylan/wslc-socket/issues/31)) ([079ba9a](https://github.com/jraylan/wslc-socket/commit/079ba9a7374d944ed4ac59625895e249d2bba400))
* give Testcontainers sessions a grace period before cleanup ([202d3ab](https://github.com/jraylan/wslc-socket/commit/202d3ab607d46555fdf6e9e4e0e5b4c033480010))
* keep paths and healthcheck arguments from being split ([7e63139](https://github.com/jraylan/wslc-socket/commit/7e63139ecf2fc7cc910f1f30e146547c20a59f3e))
* make --rm cleanup survive restarts and lost events ([80ce9ba](https://github.com/jraylan/wslc-socket/commit/80ce9ba6f080871c13b6abea53df5a41a5df3d04))
* message-mode named pipe half-close, attach lifecycle, and event-based container wait ([ab4782d](https://github.com/jraylan/wslc-socket/commit/ab4782dcb036f5d81c7b28d6ac723f99dc3d1e0f))
* never remove a container that is running or restarting by mistake ([b3a1f1c](https://github.com/jraylan/wslc-socket/commit/b3a1f1c4a1993a384bbe3ed47b5f27fcd859749c))
* normalize Docker schema defaults and tracked HostConfig fields in container inspect ([b4cf604](https://github.com/jraylan/wslc-socket/commit/b4cf60450c3fd1c3e7d2d9beef9447e899d25948)), refs [#28](https://github.com/jraylan/wslc-socket/issues/28)
* populate container list ImageID/NetworkSettings and support renaming unstarted containers ([999c9f4](https://github.com/jraylan/wslc-socket/commit/999c9f4bec56dd0b26fd190db8c1136acd5f5498))
* prevent attach hang on open socket and wait via native events ([b2be69a](https://github.com/jraylan/wslc-socket/commit/b2be69a98b41ae57b06f298a8682bae40781d668)), refs [#20](https://github.com/jraylan/wslc-socket/issues/20)
* real-time HTTP streaming for logs, build, pull/push, and multi-image save ([ad3db51](https://github.com/jraylan/wslc-socket/commit/ad3db51f88da2ea00d0bf198cf6058b636d2c98c))
* refuse a batch file as the wslc binary ([d15f926](https://github.com/jraylan/wslc-socket/commit/d15f9269bd2b228b89f1156518a0ec52bc1784b8))
* reject names that wslc would read as options ([395c02d](https://github.com/jraylan/wslc-socket/commit/395c02d677680ca077ea62c207fcfd8a5b5617a9))
* reject prune filters that would match everything ([614084c](https://github.com/jraylan/wslc-socket/commit/614084cd4b548f333d1e93dc01aa7ae3bc4c6b54))
* reject prune requests with a malformed query string ([493a6f2](https://github.com/jraylan/wslc-socket/commit/493a6f2c3c04f8180bea98344c8c0f26243b1155))
* report wslc failures to clients that only read stdout logs ([5bead96](https://github.com/jraylan/wslc-socket/commit/5bead969326695e38c135e10d0c38b890ead58e9))
* stream container logs in real time with separate stdout and stderr ([e8425e2](https://github.com/jraylan/wslc-socket/commit/e8425e2d266e08135919e5f8bfe9266f7f965561)), refs [#19](https://github.com/jraylan/wslc-socket/issues/19)
* stream NDJSON progress for image pull and push and report pull errors ([45675c8](https://github.com/jraylan/wslc-socket/commit/45675c87e87212161f0b5bdbde1b6dc8797d4eb7)), refs [#17](https://github.com/jraylan/wslc-socket/issues/17) [#29](https://github.com/jraylan/wslc-socket/issues/29)
* stream wslc image build progress and spool tar build context ([4c7732b](https://github.com/jraylan/wslc-socket/commit/4c7732b8091ad8316cecdaa9d570d29796ba8f24)), refs [#21](https://github.com/jraylan/wslc-socket/issues/21)
* support multi-image docker save in GET /images/get ([4afad97](https://github.com/jraylan/wslc-socket/commit/4afad9704c1ddc86971eb3768ec8fe4c62039036)), refs [#27](https://github.com/jraylan/wslc-socket/issues/27)
* unify container ID registration and handle --rm on fast exit and start failure ([d4e29c5](https://github.com/jraylan/wslc-socket/commit/d4e29c54445cbbadb1266fd795e9e16d8da72644)), refs [#26](https://github.com/jraylan/wslc-socket/issues/26)
* use message-mode named pipes with CloseWrite and disconnect detection ([3362e79](https://github.com/jraylan/wslc-socket/commit/3362e79400d46723b75a975bc23629cefc771639)), refs [#25](https://github.com/jraylan/wslc-socket/issues/25)
* validate and forward filters in prune endpoints ([d137888](https://github.com/jraylan/wslc-socket/commit/d137888229264f4378efe131f7104ea392fc8880))
* validate and forward filters in prune endpoints ([799ccd3](https://github.com/jraylan/wslc-socket/commit/799ccd3577d48fd24ca1108da2337c6b4b15e634)), refs [#23](https://github.com/jraylan/wslc-socket/issues/23)


### Reverts

* drop container list and rename changes from this PR ([74b8d72](https://github.com/jraylan/wslc-socket/commit/74b8d728a0641b436fbc7030c2a714953d20e772))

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
