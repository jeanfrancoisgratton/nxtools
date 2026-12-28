# Changelog

All notable changes to nxtools are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## 1.8.0 - 2026-12-28

### Added
- `assets cleanup REPO [PKG ...]`: deletes all but the latest version of the named packages (of every package if none is given), with a `-n, --dry-run` flag
- Dynamic shell completion: repository, package, blob store and environment file names, task IDs and fixed flag values are completed on TAB

### Changed
- Migrated to helperFunctions/v6

### Fixed
- `assets rm` now reports a failed deletion as such (it used to read "Unable to fetch asset info")

## 1.7.0 - 2026-10-19

### Added
- A `-f` flag to `blob rm`

## 1.6.0 - 2026-09-26

### Changed
- New Nexus URLs for all repos
- (APK) repos enforce the `-d` flag when uploading

### Fixed
- (APK) Blobstore now properly reported in `repo ls`

## 1.5.0 - 2026-09-25

### Added
- (APT) Writing the dearmored gpg public key when creating an apt-format repo

## 1.4.0 - 2026-09-25

### Added
- `-l, --latest` to `repo migrate`: only the newest version of each package is migrated, reusing the same latest-version resolution as `assets ls -l`/`assets fetch`

## 1.3.3 - 2026-09-16

### Added
- `task list/run/stop/create` and `blob compact`
- Task creation currently only supports `blobstore.compact`, with full schedule support (manual/once/hourly/daily/weekly/monthly/cron)
- Compact task lookups match by actual configured target (`properties.blobstoreName`), not by name

## 1.3.2 - 2026-09-15

### Added
- APK and APT now support repo creation/migration with auto-generated signing keys

## 1.3.1 - 2026-09-15

### Changed
- Dynamic version numbering change is now scripted (`version-bump.sh`, `src/cmd/root.go`)
- No build occurs on `go vet` or `go test` failure

## 1.3.0 - 2026-09-15

### Fixed
- `repo migrate`, that was compiling, but broken

## 1.2.1 - 2026-07-31

### Changed
- Reverted change that demoted `assets upload` and `assets download` as second-class citizen functions; reverted them as first-class citizens

## 1.2.0 - 2026-07-29

### Changed
- Completed the `repo migrate` command

### Removed
- The `reindex` command

## 1.1.4 - 2026-07-24

### Fixed
- Raw format support could not properly sort various versions of a package as it lacks support for the `/service/rest/v1/search` endpoint

## 1.1.3 - 2026-07-23

### Fixed
- Private/public signing keypair generation for APK packages

## 1.1.2

### Added
- First attempt at signing APK repo

## 1.1.1 - 2026-07-23

### Fixed
- The default root path in Alpine repos

## 1.1.0 - 2026-07-20

### Added
- `assets fetch` to get the latest version of `PACKAGE` in `REPO`

## 1.0.2 - 2026-07-20

### Changed
- CI/CD nearly automated

## 1.0.1 - 2026-07-20

### Fixed
- apkbuild upload specs

## 1.0.0 - 2026-07-18

First stable (1.0.0) release.

### Added
- Alpine/APK repo format
- REST client honours NEXUS_* environment variables
- Unit tests across packages

### Fixed
- yum deploy-policy check

## 0.91.00 - 2026-05-30

### Fixed
- Missing wiring of completionCmd to rootCmd

## 0.85.00 - 2026-03-25

### Added
- Support for the docker repo format
- A repo migration feature

## 0.80.00 - 2026-03-25

### Added
- `repo reindex` can now be called from `repo upload`

## 0.75.00 - 2026-03-25

### Added
- Yum and maven2 support

### Changed
- Moved the `repo reindex` command to another endpoint

## 0.72.00 - 2026-03-24

### Added
- Support for APT and *generic* repo formats

## 0.50.00 - 2026-03-14

### Added
- Completed blobs and assets

## 0.10.00 - 2026-01-28

Initial version.
