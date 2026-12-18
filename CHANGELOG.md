# Changelog

All notable changes to this project are documented in this file.

For releases after 5.4.0, [release-please](https://github.com/googleapis/release-please) generates each entry from the Conventional Commits PR titles merged since the previous release. Entries for 5.4.0 and older follow the [Keep a Changelog](https://keepachangelog.com/en/1.0.0/) format. This project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [5.8.0](https://github.com/grafana/sqlds/compare/v5.7.0...v5.8.0) (2026-12-18)


### 🎉 Features

* add catalog search for SQL data sources ([#343](https://github.com/grafana/sqlds/issues/343)) ([157a693](https://github.com/grafana/sqlds/commit/157a693f3b703d677bbd8725a19c68e00178af49))
* **pool:** bind connections to forwarded credentials and apply Grafana pool limits ([#336](https://github.com/grafana/sqlds/issues/336)) ([9fa18e9](https://github.com/grafana/sqlds/commit/9fa18e9657ab5b3ae10d68e699d5f4f7bedbcdcb))


### 🐛 Bug Fixes

* keep a pool the driver shares open when a concurrent miss loses ([#344](https://github.com/grafana/sqlds/issues/344)) ([0ce3e08](https://github.com/grafana/sqlds/commit/0ce3e08d6d1333ddde5f900bb0426aef9b2838ab))
* **query:** keep the error source that the driver attached ([#340](https://github.com/grafana/sqlds/issues/340)) ([3d25f3a](https://github.com/grafana/sqlds/commit/3d25f3a2c24185ce6e011156ed7b78a45a0be31f))


### 🏗️ Builds

* drop the go-sql-driver/mysql requirement from the sqlds module ([#339](https://github.com/grafana/sqlds/issues/339)) ([a4f85f1](https://github.com/grafana/sqlds/commit/a4f85f153223c53d8de4c729ba2b8066e55ef93f))

## [5.7.0](https://github.com/grafana/sqlds/compare/v5.6.0...v5.7.0) (2026-12-01)


### 🎉 Features

* **pool:** add a connection pool manager with idle eviction and leases ([#335](https://github.com/grafana/sqlds/issues/335)) ([4dc79b4](https://github.com/grafana/sqlds/commit/4dc79b4a7f4bea81abba2f0308a3abd62480a3b4))


### 🐛 Bug Fixes

* **health:** record the error source of a failed connection in metrics ([#331](https://github.com/grafana/sqlds/issues/331)) ([01ef914](https://github.com/grafana/sqlds/commit/01ef914a4e7a409a610608ca79c6585e3f7a2e6c))

## [5.6.0](https://github.com/grafana/sqlds/compare/v5.5.0...v5.6.0) (2026-11-23)


### 🎉 Features

* **longtowide:** turn the cell limit off by default and read GF_PLUGIN_LONG_TO_WIDE_CELL_LIMIT ([#330](https://github.com/grafana/sqlds/issues/330)) ([0ca0770](https://github.com/grafana/sqlds/commit/0ca0770e4e9b801599a84318d06ac3c4d0ee352d))


### 🐛 Bug Fixes

* do not panic on null connectionArgs when forwarding headers ([#328](https://github.com/grafana/sqlds/issues/328)) ([9aef470](https://github.com/grafana/sqlds/commit/9aef470148d447da6cdaa1d62a819d7d5b66b17b))
* **health:** report connection failures as downstream errors ([#326](https://github.com/grafana/sqlds/issues/326)) ([1b8c09d](https://github.com/grafana/sqlds/commit/1b8c09dfda971ebe54622d41eb08ec39002ca1a7))
* **query:** handle null connectionArgs when forwarding headers ([9aef470](https://github.com/grafana/sqlds/commit/9aef470148d447da6cdaa1d62a819d7d5b66b17b))

## [5.5.0](https://github.com/grafana/sqlds/compare/v5.4.0...v5.5.0) (2026-11-17)


### 🎉 Features

* **connector:** evict idle pools and read forwarded headers after MutateQueryData ([#313](https://github.com/grafana/sqlds/issues/313)) ([06b468e](https://github.com/grafana/sqlds/commit/06b468e86be8eb08088628cb8c064efc087c35aa))


### 🐛 Bug Fixes

* cap the long-to-wide pivot at a configurable cell limit ([#307](https://github.com/grafana/sqlds/issues/307)) ([fbb066a](https://github.com/grafana/sqlds/commit/fbb066a2b9ae2dbc1e24cf877336dd52e3a48e50))
* **deps:** update backend dependencies ([#319](https://github.com/grafana/sqlds/issues/319)) ([dc019d9](https://github.com/grafana/sqlds/commit/dc019d984f0ebc90e9c5c99cb4e9d4414dc0ee3e))
* **deps:** update backend dependencies ([#321](https://github.com/grafana/sqlds/issues/321)) ([1743789](https://github.com/grafana/sqlds/commit/17437890d79530903a9fcb1880f1d049d4936884))
* **deps:** update module github.com/grafana/grafana-plugin-sdk-go to v0.299.0 ([#322](https://github.com/grafana/sqlds/issues/322)) ([a3865ed](https://github.com/grafana/sqlds/commit/a3865ed128370c4fc8c1ce15a2803d99e5a60549))


### 🤖 Continuous Integration

* enforce conventional commit pr titles and adopt release-please ([#312](https://github.com/grafana/sqlds/issues/312)) ([7febf1c](https://github.com/grafana/sqlds/commit/7febf1cebc68aee34b2ffc3eddf2e87e9f5191c0))

## [5.4.0]

### Added

- `DriverSettings.MaxOpenConns`, `MaxIdleConns` and `ConnMaxLifetime` let a driver bound the pool of every `*sql.DB` sqlds caches for a data source; zero falls back to the Grafana `[sql_datasources]` defaults by @adamyeats in #311

### Changed

- The `Connector` now applies the Grafana `[sql_datasources]` defaults (100 open, 100 idle, 4 hour lifetime when unset) to every `*sql.DB` it opens, unless the driver sets `DriverSettings` pool fields or bounds the pool itself inside `Connect`. Pools were previously unbounded for every driver except ClickHouse by @adamyeats in #311

### Fixed

- A `*sql.DB` that `Reconnect` or `GetConnectionFromQuery` opens after the `Connector` is disposed is no longer cached, and is closed when the request's context ends. Nothing closed it before, so each such retry leaked a pool by @adamyeats in #315

### Documentation

- Document converter matching for driver-supplied converters, including `InputTypeMatcher` for parameterised column types by @adamyeats in #297

### Dependencies

- chore: bumps to fix some go vulnerabilities by @njvrzm in #306
- fix(deps): update backend dependencies by @renovate-sh-app[bot] in #300
- fix(deps): update backend dependencies by @renovate-sh-app[bot] in #308
- chore(deps): update module github.com/prometheus/procfs to v0.23.0 by @renovate-sh-app[bot] in #318
- chore(deps): update github actions to v7 and the MySQL test image to 26.7 by @renovate-sh-app[bot] in #310

## [5.3.1]

### Fixed

- Soft-fail bootstrap `Connect` in `NewConnector` so CallResource routes can register when the DB is not ready yet; connect on demand from query and health paths by @iwysiu in #305

## [5.3.0]

### Added

- perf: Plumb RowCapacityHint through DBQuery to presize frame fields by @adamyeats in #240
- Add add-to-project workflow by @aangelisc in #290

### Dependencies

- chore: use shared data-sources Renovate base preset by @aangelisc in #291
- chore(deps): update backend dependencies (major) by @renovate-sh-app[bot] in #294

## [5.2.0]

### Added

- feat: emit response-size histograms from DBQuery by @adamyeats in #241
- perf: reduce per-query allocations on hot path by @adamyeats in #239
- Security improvements by @aangelisc in #255
- Add pluggable Interpolator extension point by @odemkovych in #269
- Add pluggable ConnectionCache extension point by @odemkovych in #267

### Fixed

- Remove unneeded workflow by @aangelisc in #266
- Fix: don't close the database if we can't create a new connection by @njvrzm in #287

### Dependencies

- chore(deps): update actions/checkout action to v6.0.3 by @renovate-sh-app[bot] in #265
- fix(deps): update module github.com/grafana/grafana-plugin-sdk-go to v0.292.1 by @renovate-sh-app[bot] in #259
- fix(security/unknown/): update security golang.org/x/crypto to v0.52.0 [security] by @renovate-sh-app[bot] in #262
- chore(deps): update mysql docker tag to v9.7 by @renovate-sh-app[bot] in #257
- chore(deps): update mysql:9.7 docker digest to e370cd5 by @renovate-sh-app[bot] in #268
- chore(deps): update actions/checkout action to v7 by @renovate-sh-app[bot] in #270
- chore(deps): update module go.yaml.in/yaml/v2 to v2.4.4 by @renovate-sh-app[bot] in #280
- chore(deps): update module github.com/pierrec/lz4/v4 to v4.1.27 by @renovate-sh-app[bot] in #279
- chore(deps): update module github.com/olekukonko/ll to v0.1.8 by @renovate-sh-app[bot] in #278
- chore(deps): update module github.com/mattn/go-runewidth to v0.0.24 by @renovate-sh-app[bot] in #277

## [5.1.1]

### Fixed

- Allow `{}` to be treated as an empty `ConnectionArgs`, preventing a false `MissingMultipleConnectionsConfig` error (#235)

### Dependencies

- Updated google.golang.org/grpc to v1.79.3 [security] (#233)

### Infrastructure

- Updated actions/setup-go to v6.4.0 (#234)

## [5.1.0]

### Added

- Added support for intercepting CallResource by the datasource (#231)

### Dependencies

- Bumped github.com/grafana/grafana-plugin-sdk-go to v0.290.1 (#218, #225, #226, #230)
- Updated filippo.io/edwards25519 to v1.1.1 [security] (#227)
- Updated go.opentelemetry.io/otel/sdk to v1.40.0 [security] (#228)

## [5.0.4]

### Dependencies

- Bumped github.com/grafana/grafana-plugin-sdk-go to v0.284.0 (#203, #209, #210, #213)
- Updated golang.org/x/crypto [security] (#205, #208)

## [5.0.3]

### Changed

- Add debug logs to connection management (#201)

## [5.0.2]

### Changed

- Hash connectionArgs when used as cache key (#199)

## [5.0.1]

### Dependencies

- Bumped github.com/grafana/grafana-plugin-sdk-go (#192)

## [5.0.0]

### Added

- Added QueryErrorMutator (#190)

### Changed

- **Breaking change** IsPGXConnectionError has been removed. Removed PGX v5/PostgreSQL-specific error detection (#190)

## [4.2.7]

### Changed

- Fix error source in QueryData (#180)

## [4.2.6]

### Changed

- Pass down Context to Ping method (#179)

## [4.2.5]

### Changed

- Improved error handling (#177)

## [4.2.4]

### Changed

- Improved panic error recovery (#176)

### Dependencies

- Bumped github.com/grafana/grafana-plugin-sdk-go (#175)
- Bumped github.com/go-sql-driver/mysql in the all-go-dependencies group (#174)

## [4.2.3]

### Added

- Added panic recovery mechanism (#173)

### Dependencies

- Bumped github.com/grafana/grafana-plugin-sdk-go (#171)
- Bumped actions/setup-go in the all-github-action-dependencies group (#172)

### Infrastructure

- Updated workflows (#170)

## [4.2.2]

### Dependencies

- Bumped the all-go-dependencies group with 2 updates (#167)
- Bumped golang.org/x/net from 0.36.0 to 0.38.0 in the go_modules group (#168)
- Bumped github.com/go-sql-driver/mysql in the all-go-dependencies group (#166)
- Bumped the all-go-dependencies group across 1 directory with 2 updates (#164)

## [4.2.1]

### Added

- Made row limit configurable (#165)

## [4.2.0]

### Added

- Enabled dataproxy.row_limit configuration option from Grafana (#162)

### Dependencies

- Bumped the all-go-dependencies group with 2 updates (#160)
- Bumped golang.org/x/net from 0.35.0 to 0.36.0 in the go_modules group (#161)
- Bumped the all-go-dependencies group across 1 directory with 4 updates (#159)
- Bumped github.com/grafana/grafana-plugin-sdk-go (#157)
- Bumped github.com/grafana/grafana-plugin-sdk-go from 0.263.0 to 0.265.0 (#155)
- Bumped grafana-plugin-sdk-go and removed experimental error source (#153)

## [4.1.7]

### Fixed

- Fixed: return error if not nil when connecting (#151)

### Dependencies

- Bumped x/net to v0.33.0 (#150)
- Bumped github.com/grafana/grafana-plugin-sdk-go (#149)

## [4.1.6]

### Dependencies

- Bumped golang.org/x/crypto from 0.29.0 to 0.31.0 in the go_modules group (#148)
- Bumped github.com/grafana/grafana-plugin-sdk-go (#146)
- Bumped the all-go-dependencies group with 2 updates (#145)
- Bumped github.com/grafana/grafana-plugin-sdk-go (#144)

## [4.1.5]

### Added

- Added pre and post health check methods (#147)

### Dependencies

- Bumped golang.org/x/crypto from 0.29.0 to 0.31.0 in the go_modules group (#148)
- Bumped github.com/grafana/grafana-plugin-sdk-go (#146)
- Bumped the all-go-dependencies group with 2 updates (#145)
- Bumped github.com/grafana/grafana-plugin-sdk-go (#144)

## [4.1.4]

### Fixed

- Fixed error source coming from getFrames function (#142)
- Fixed mistyped macros being incorrectly reported as plugin error (#141)

### Infrastructure

- Migrated from Drone to GitHub Actions (#143)

## [4.1.3]

### Fixed

- Fixed: mark incorrect macros arguments error as downstream (#140)
- Fixed: implement InstanceDisposer to close db connections (#136)

### Dependencies

- Updated dependencies and added Dependabot configuration (#138)

### Infrastructure

- Bumped actions/checkout in the all-github-action-dependencies group (#139)

## [4.1.2]

### Security

- Updated dependencies for CVE fixes (#134)

## [4.1.1]

### Changed

- Updated Go version and SDK version (#130)

### Dependencies

- Bumped google.golang.org/grpc from 1.64.0 to 1.64.1 (#129)

## [4.1.0]

### Added

- Added support for context modification (#127)

## [4.0.0]

### Changed

- **BREAKING**: Major version release v4.0.0 (#126)
- Updated grafana-plugin-sdk-go to v0.233.0 (#125)

### Improved

- Enhanced test coverage with more no-error checks (#123)

## [3.4.2]

### Fixed

- Adjusted handling of zero-rows results (#121)

## [3.4.1]

### Added

- Added SLO support: capture query and health duration with error source labeling (#122)

## [3.4.0]

### Added

- Unit tests for zero-rows-returned situations (#119)
- Capture duration and label with error source (#116)
- Return executed query string when error occurs (#117)

### Fixed

- Fixed Next() method in tests (#120)

### Documentation

- Added release instructions (#115)

## [3.3.0]

### Dependencies

- Updated grafana-plugin-sdk-go to v0.231.0 (#114)

## [3.2.0]

### Added

- Added multi timeseries return format (#106)

### Changed

- Used functions migrated to sqlutil (#107)

### Infrastructure

- Added CODEOWNERS file (#104)

## [3.1.0]

### Added

- Added error source support (#103)

## [3.0.0]

### Changed

- **BREAKING**: Major version release v3.0.0 (#102)
- Updated Go plugin SDK to 0.184.0 (#100)
- Enhanced error source functionality (#99)

### Documentation

- Updated installation instructions (#101)

## [2.7.2]

### Fixed

- Fixed functions passed into macros with multiple arguments to parse correctly (#98)

### Added

- Added capability for implementing datasources to set query args (#95)

## [2.7.1]

### Added

- Added QueryFailTimes check to the test driver (#94)

## [2.7.0]

### Added

- Added test driver functionality (#93)

## [2.6.0]

### Added

- Added query errors handling (#92)

## [2.5.1]

### Added

- Added header forwarding capability (#90)

## [2.5.0]

### Added

- Added support for mutateResponse functionality (#89)

## [2.4.1]

### Fixed

- Fixed map write panic (#88)

## [2.4.0]

### Added

- Added QueryMutator interface for driver (#87)

### Infrastructure

- Used organization ISSUE_COMMANDS_TOKEN with reduced scope (#86)

## [2.3.21]

### Added

- Added format option for trace (#81)

### Fixed

- Fixed macro parsing issues:
  - Close macro match on space if no arguments (#83)
  - Fixed parsing macros in more complex queries (#78)
- Fixed connection leak on query retry reconnect (#79)

### Improved

- Added retry on message functionality (#80)

## [2.3.0]

### Added

- Updated Completable interface with custom options (#47)

## [2.2.0]

### Added

- Added default macros support (#45)

### Fixed

- Fixed panic issues (#40)
- Fixed integration test backoff/limit

## [2.1.0]

### Added

- Added support for logs format (#38)

## [2.0.3]

### Fixed

- Fixed error frame return during macro parsing errors (#37)

## [2.0.2]

### Added

- Added integration tests
- Added tests for query timeout
- Added backoff mechanism with ticker

## [2.0.1]

### Changed

- Updated import path to v2

## [2.0.0]

### Changed

- **BREAKING**: Major version release v2.0.0 (#33)
- Updated import path to v2 (#33)
- Used QueryContext for context cancellation handling
- Replaced github.com/pkg/errors with stdlib

### Added

- Added query args to modify current DB (#30)
- Added timeout functionality with no results fallback
- Added support for any route (#29)

## [1.3.0]

### Added

- Added ability to modify query FillMode (#27)

### Infrastructure

- Signed Drone's configuration YAML file for repository protection

## [1.2.0]

### Added

- Added schema evaluation when requesting tables (#24)
- Added macros with no arguments support (#23)
- Added possible macros to Query struct (#22)
- Added ability to return tables, schemas and columns as resources (#21)
- Used refId as frame name (#18)

## [1.0.0]

### Added

- Initial stable release of sqlds
- Core SQL datasource functionality
- Basic macro support
- Connection management

## About

This changelog documents changes for the `sqlds` package, which provides a common foundation for SQL-driven datasources in Grafana. The package centralizes common SQL datasource logic to reduce code duplication across datasources like Postgres, MySQL, and MSSQL.
