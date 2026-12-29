## [1.2.4](https://github.com/michaeldelorenzo/x/compare/v1.2.3...v1.2.4) (2026-12-29)

### Bug Fixes

* **deps:** bump go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp from 0.22.0 to 0.24.0 ([#20](https://github.com/michaeldelorenzo/x/issues/20)) ([91557f2](https://github.com/michaeldelorenzo/x/commit/91557f2023a47065188b1bc4765e4666adc1bc9b))

## [1.2.3](https://github.com/michaeldelorenzo/x/compare/v1.2.2...v1.2.3) (2026-12-11)

### Bug Fixes

* **deps:** bump go.opentelemetry.io/otel/sdk/log from 0.22.0 to 1.47.0 ([#19](https://github.com/michaeldelorenzo/x/issues/19)) ([a4595d9](https://github.com/michaeldelorenzo/x/commit/a4595d99990c5d6e71a19d3dd246718d27e822ba))

## [1.2.2](https://github.com/michaeldelorenzo/x/compare/v1.2.1...v1.2.2) (2026-12-10)

### Bug Fixes

* **deps:** bump go.opentelemetry.io/otel/sdk from 1.46.0 to 1.47.0 ([#18](https://github.com/michaeldelorenzo/x/issues/18)) ([f5d1b52](https://github.com/michaeldelorenzo/x/commit/f5d1b5208213bf3d531c7d8ef3aea2519399db2a))

## [1.2.1](https://github.com/michaeldelorenzo/x/compare/v1.2.0...v1.2.1) (2026-12-10)

### Bug Fixes

* **deps:** bump go.opentelemetry.io/otel/trace from 1.46.0 to 1.47.0 ([#17](https://github.com/michaeldelorenzo/x/issues/17)) ([8f9d0f3](https://github.com/michaeldelorenzo/x/commit/8f9d0f3c2d3b2619524a51cd9bbe263849b37fdf))

## [1.2.0](https://github.com/michaeldelorenzo/x/compare/v1.1.7...v1.2.0) (2026-12-10)

### Features

* **xlog:** ExtraCores + OpenTelemetry (OTLP) logs sink ([#16](https://github.com/michaeldelorenzo/x/issues/16)) ([0a0cd1e](https://github.com/michaeldelorenzo/x/commit/0a0cd1e3016360d3615871e5883cf3ea45c12e0e))

## [1.1.7](https://github.com/michaeldelorenzo/x/compare/v1.1.6...v1.1.7) (2026-10-09)

### Bug Fixes

* **deps:** bump google.golang.org/grpc from 1.83.1 to 1.83.2 ([#14](https://github.com/michaeldelorenzo/x/issues/14)) ([191aa05](https://github.com/michaeldelorenzo/x/commit/191aa05e0a66dddfe1e4c54c3ceff5fe37025bc5))

## [1.1.6](https://github.com/michaeldelorenzo/x/compare/v1.1.5...v1.1.6) (2026-09-02)

### Bug Fixes

* **deps:** bump google.golang.org/grpc from 1.82.1 to 1.83.1 ([#11](https://github.com/michaeldelorenzo/x/issues/11)) ([ac349ee](https://github.com/michaeldelorenzo/x/commit/ac349ee840e07d7930d810580e814d98be87d70a))
* pin conventional-changelog-conventionalcommits version in release workflow ([#12](https://github.com/michaeldelorenzo/x/issues/12)) ([1961c13](https://github.com/michaeldelorenzo/x/commit/1961c136005826da4adf0690f70ac5f9d3a61845)), closes [#1926](https://github.com/michaeldelorenzo/x/issues/1926)

## [1.1.5](https://github.com/michaeldelorenzo/x/compare/v1.1.4...v1.1.5) (2026-08-18)

## [1.1.4](https://github.com/michaeldelorenzo/x/compare/v1.1.3...v1.1.4) (2026-07-25)

## [1.1.3](https://github.com/michaeldelorenzo/x/compare/v1.1.2...v1.1.3) (2026-07-03)

## [1.1.2](https://github.com/michaeldelorenzo/x/compare/v1.1.1...v1.1.2) (2026-04-09)

### Bug Fixes

* use entry.Message for Sentry event titles and harden provider reliability ([#6](https://github.com/michaeldelorenzo/x/issues/6)) ([a0e354d](https://github.com/michaeldelorenzo/x/commit/a0e354d44ca4decedc0209d54b74cfb2325b5243)), closes [#5](https://github.com/michaeldelorenzo/x/issues/5)

## [1.1.1](https://github.com/michaeldelorenzo/x/compare/v1.1.0...v1.1.1) (2026-03-19)

### Bug Fixes

* **deps:** bump google.golang.org/grpc from 1.76.0 to 1.79.3 ([#4](https://github.com/michaeldelorenzo/x/issues/4)) ([cd192d8](https://github.com/michaeldelorenzo/x/commit/cd192d8c9884d6e2ad9f6dbb57a1d07ebb6139ce))

## [1.1.0](https://github.com/michaeldelorenzo/x/compare/v1.0.0...v1.1.0) (2025-10-25)

### Features

* Add multi-provider support to xlog package ([#3](https://github.com/michaeldelorenzo/x/issues/3)) ([9290920](https://github.com/michaeldelorenzo/x/commit/9290920f438808afd340d8f13edb3c46ff3d51d0))

## 1.0.0 (2025-10-21)

### ⚠ BREAKING CHANGES

* Users must update their imports:
- Old: import "github.com/michaeldelorenzo/x/pkg/..."
- New: import "github.com/michaeldelorenzo/x/v2/pkg/..."

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude <noreply@anthropic.com>
* Upgrade to Go 1.25 and restructure codebase (#1)

### Features

* Add semantic release flow. ([1668eac](https://github.com/michaeldelorenzo/x/commit/1668eac6d57bce827b07939bf09bae9788aa808d))
* Add Sentry support to xapm package ([#2](https://github.com/michaeldelorenzo/x/issues/2)) ([09abbde](https://github.com/michaeldelorenzo/x/commit/09abbdee708b4b8709512ae738baa05c347f0645))
* Upgrade to Go 1.25 and restructure codebase ([#1](https://github.com/michaeldelorenzo/x/issues/1)) ([0a730ac](https://github.com/michaeldelorenzo/x/commit/0a730acd20faecfef4c05f1d631ee8085e4e1fc3))

### Bug Fixes

* Add conventional-changelog-conventionalcommits dependency ([a89243d](https://github.com/michaeldelorenzo/x/commit/a89243d4cc8d7429a64e603b8478298b73715521))
* Configure semantic-release to recognize conventionalcommits syntax ([ccd522e](https://github.com/michaeldelorenzo/x/commit/ccd522eead9ec9a4e16e1d2853d1c356aafee84b))
* Update permissions. ([34b112a](https://github.com/michaeldelorenzo/x/commit/34b112a52206655d80eacba79e06f17c99de0c14))
* Update setting token. ([3559abe](https://github.com/michaeldelorenzo/x/commit/3559abe974ae7c6f44aa2c29d96e373bad732e18))

### Miscellaneous Chores

* Update module path to v2 ([e49d09b](https://github.com/michaeldelorenzo/x/commit/e49d09bbd85b6e8897e6ba3df29b8abb16580167))

## [3.0.0](https://github.com/michaeldelorenzo/x/compare/v2.1.0...v3.0.0) (2025-10-21)

### ⚠ BREAKING CHANGES

* Users must update their imports:
- Old: import "github.com/michaeldelorenzo/x/pkg/..."
- New: import "github.com/michaeldelorenzo/x/v2/pkg/..."

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude <noreply@anthropic.com>

### Miscellaneous Chores

* Update module path to v2 ([e49d09b](https://github.com/michaeldelorenzo/x/commit/e49d09bbd85b6e8897e6ba3df29b8abb16580167))

## [2.1.0](https://github.com/michaeldelorenzo/x/compare/v2.0.0...v2.1.0) (2025-10-21)

### Features

* Add Sentry support to xapm package ([#2](https://github.com/michaeldelorenzo/x/issues/2)) ([09abbde](https://github.com/michaeldelorenzo/x/commit/09abbdee708b4b8709512ae738baa05c347f0645))

## [2.0.0](https://github.com/michaeldelorenzo/x/compare/v1.0.0...v2.0.0) (2025-10-21)

### ⚠ BREAKING CHANGES

* Upgrade to Go 1.25 and restructure codebase (#1)

### Features

* Upgrade to Go 1.25 and restructure codebase ([#1](https://github.com/michaeldelorenzo/x/issues/1)) ([0a730ac](https://github.com/michaeldelorenzo/x/commit/0a730acd20faecfef4c05f1d631ee8085e4e1fc3))

### Bug Fixes

* Add conventional-changelog-conventionalcommits dependency ([a89243d](https://github.com/michaeldelorenzo/x/commit/a89243d4cc8d7429a64e603b8478298b73715521))
* Configure semantic-release to recognize conventionalcommits syntax ([ccd522e](https://github.com/michaeldelorenzo/x/commit/ccd522eead9ec9a4e16e1d2853d1c356aafee84b))

# 1.0.0 (2025-03-31)


### Bug Fixes

* Update permissions. ([34b112a](https://github.com/michaeldelorenzo/x/commit/34b112a52206655d80eacba79e06f17c99de0c14))
* Update setting token. ([3559abe](https://github.com/michaeldelorenzo/x/commit/3559abe974ae7c6f44aa2c29d96e373bad732e18))


### Features

* Add semantic release flow. ([1668eac](https://github.com/michaeldelorenzo/x/commit/1668eac6d57bce827b07939bf09bae9788aa808d))
