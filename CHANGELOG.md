# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.1.0] - 2026-12-23

Brings the Step up to date with Shorebird CLI 1.6.161.

### Added
- `release_mode` input: `build_and_upload` (default), `build_only` (`--no-upload`, writes a release
  manifest without publishing, e.g. to re-sign the build first) and `upload_only` (`--upload-from`,
  publishes a `build_only` run's manifest). `export_dir` (`--export-dir`, per-platform subdirectories when
  releasing both) and `release_manifest_list` inputs support them, and the
  `SHOREBIRD_RELEASE_MANIFEST_PATH_LIST` / `SHOREBIRD_RELEASE_FILES_TO_SIGN_LIST` outputs connect the two
  runs.
- `patch_signing` (`--no-patch-signing` when `false`) and `public_key_path` (`--public-key-path`) inputs.
  Shorebird has embedded a Shorebird-managed patch-signing key in every release by default since 1.6.132.
- `patch_group_list` input (repeated `--patch-group`).
- `native_cache` input (`--native-cache`).
- `SHOREBIRD_RELEASE_ID` and `SHOREBIRD_RELEASE_FLUTTER_VERSION` outputs.

### Changed
- Releases now run with Shorebird's `--json` output, so `SHOREBIRD_RELEASE_VERSION` is read from the CLI's
  JSON result instead of being scraped from its logs (still used as a fallback).
- With `flutter_version` empty, a top-level `flutter_version` pinned in the project's `shorebird.yaml` is now
  respected: the Step no longer overrides it with the auto-detected system Flutter version. Auto-detection
  is only used when there's no pin.
- `shorebird_token` must be a Shorebird API key (`sb_api_...`): the Step now fails fast with a clear message
  for anything else, such as a legacy `shorebird login:ci` token, which the Shorebird CLI no longer accepts.
- Documented `flutter_version`'s `system`, `fvm`, `latest` and `major.minor` values, the Flutter 3.24.0
  minimum for new releases, and that caching `~/.shorebird` matters much less now that fresh installs
  download a prebuilt CLI.

## [2.0.0] - 2026-11-10

Addresses the Bitrise StepLib review feedback on the 1.0.0 submission
([bitrise-steplib#5223](https://github.com/bitrise-io/bitrise-steplib/pull/5223)). Major version bump
because inputs were renamed/removed.

### Changed
- **Breaking:** renamed list inputs to use the `_list` suffix, per Bitrise's step input guidelines:
  `dart_defines` -> `dart_define_list`, `dart_define_files` -> `dart_define_file_list`,
  `android_target_platform` -> `android_target_platform_list`.
- **Breaking:** `shorebird_token` no longer defaults to `$SHOREBIRD_TOKEN` - it's now empty and must be set
  explicitly (e.g. to `$SHOREBIRD_TOKEN`).
- Step title is now "Create Shorebird Release".
- `flutter_version` is no longer marked required, since leaving it empty auto-detects the version.

### Added
- `deps` block declaring `curl` and `git` (brew and apt_get).
- `SHOREBIRD_CLI_REVISION` output: the git revision of the Shorebird CLI used, for use in Save Cache keys
  so the `~/.shorebird` cache is refreshed whenever Shorebird updates.
- A Shorebird CLI restored from cache is now upgraded (`shorebird upgrade`) before use, so cached installs
  pick up new Shorebird releases like a fresh install does.

### Removed
- **Breaking:** `cache_level` input and all built-in (legacy) caching. Use Bitrise's key-based caching
  Steps instead (Restore/Save Dart, Gradle, Cocoapods Cache, and Restore/Save Cache for `~/.shorebird`) -
  see the "Caching" section of the Step description.

## [1.0.0] - 2026-09-16

Initial release. Builds and publishes a new Shorebird release (`shorebird release`) for iOS and/or
Android. Split out of the combined Shorebird Build step into a dedicated, single-purpose step closely
mirroring [docs.shorebird.dev/code-push/release](https://docs.shorebird.dev/code-push/release/).

### Added
- `platform` (`both`/`ios`/`android`), `flutter_version` (auto-detects from the installed system Flutter
  if left empty), `flavor`, `target`, `build_name`, `build_number`, `dry_run`, `obfuscate`,
  `split_debug_info` inputs, mirroring the docs' Options table.
- `ios_codesign`, `ios_codesign_identity`, `ios_export_method`, `ios_export_options_plist` inputs,
  mirroring the docs' iOS-specific options.
- `android_output_type` (maps to `--artifact`) and `android_target_platform` (maps to `--target-platform`,
  for building a smaller APK for one architecture).
- `dart_defines` / `dart_define_files` inputs for `--dart-define` / `--dart-define-from-file`.
- `ios_additional_params` / `android_additional_params` (forwarded to the underlying `flutter build` after
  a literal `--`) and a generic `additional_params` escape hatch for rarely-needed flags.
- Release Flutter version auto-sync: fails fast with a clear error if Flutter isn't installed on `PATH`
  and no explicit `flutter_version` was set.
- Shorebird CLI install-or-restore handling (`~/.shorebird`), with a `shorebird.yaml` pre-flight check that
  fails with a clear, actionable error message if it's missing from the project root.
- iOS codesign-identity handling.
- Artifact export: `BITRISE_APK_PATH(_LIST)`, `BITRISE_AAB_PATH(_LIST)`, `BITRISE_IPA_PATH`.
- Dependency caching (`cache_level: all`): pub packages, Android (Gradle), Cocoapods/Carthage, and the
  installed Shorebird CLI itself.
- Best-effort `SHOREBIRD_RELEASE_VERSION` output, parsed from the Shorebird CLI's stdout/stderr (it has no
  machine-readable output for `release`).

[2.1.0]: https://github.com/uptech/bitrise-step-shorebird-release/releases/tag/2.1.0
[2.0.0]: https://github.com/uptech/bitrise-step-shorebird-release/releases/tag/2.0.0
[1.0.0]: https://github.com/uptech/bitrise-step-shorebird-release/releases/tag/1.0.0
