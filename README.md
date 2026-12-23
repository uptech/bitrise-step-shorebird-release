# Create Shorebird Release

[![Step changelog](https://shields.io/github/v/release/uptech/bitrise-step-shorebird-release?include_prereleases&label=changelog&color=blueviolet)](https://github.com/uptech/bitrise-step-shorebird-release/releases)

Builds and publishes a new Shorebird release for iOS and/or Android.

<details>
<summary>Description</summary>

Runs [`shorebird release`](https://docs.shorebird.dev/code-push/release/) - a drop-in replacement for
`flutter build` that compiles your app and uploads its Dart artifacts to Shorebird's servers as the
baseline future patches diff against. You still need to upload the generated artifact
(`.ipa`/`.apk`/`.aab`) to the App Store / Play Store yourself (or via a follow-up deploy Step) - Shorebird
doesn't do that part.

### Flutter version

Shorebird maintains its own private Flutter cache, independent of any system-installed Flutter. The
Flutter version a release builds with is picked in this order:
1. **Flutter version**, if set - a version (`3.50.4`), a `major.minor` prefix (`3.50`), a Flutter commit,
   or one of Shorebird's special values: `system`, `fvm` or `latest`.
2. A top-level `flutter_version` pinned in your project's `shorebird.yaml` - the Step passes no
   `--flutter-version` so Shorebird uses the pin.
3. Otherwise, the version of the system Flutter already on `PATH` (via `flutter --version --machine`),
   keeping the Shorebird-built binary in lockstep with whatever Flutter version the rest of your workflow
   uses. If Flutter isn't installed/found on `PATH` at all, the Step fails with a clear error - a Flutter
   Install (or FVM) Step must run before this one in that case.

New Android and iOS releases require Flutter 3.24.0 or newer.

### Releasing for multiple platforms

Set **Platform** to `both` to release iOS and Android in one Step run - each platform is built and
published as its own `shorebird release` invocation, registered together as one version release.
Releasing for iOS (or both iOS and Android together) requires a macOS runner.

### Patch signing

Since Shorebird CLI 1.6.132, every release embeds a Shorebird-managed patch-signing key by default, so
devices only install patches signed for your organization. To sign patches with your own key instead,
set **Public key path** (or pass `--public-key-cmd=...` in **Additional parameters**). Set **Patch
signing?** to `false` to build a release whose patches are unsigned - not allowed if your Shorebird
enterprise requires patch signing.

### Patch groups

Set **Patch groups** to tag the release into one or more patch groups (up to 10), so `shorebird patch`
and the `shorebird patches` commands can act on every active release in a group at once.

### Building now, publishing later

Set **Release mode** to `build_only` to build and check the release without publishing it - for example,
to re-sign the `.aab`/`.ipa` with a separate signing Step, or gate publishing on QA. Shorebird writes a
release manifest, exported as `SHOREBIRD_RELEASE_MANIFEST_PATH_LIST`, and the files to sign are exported
as `SHOREBIRD_RELEASE_FILES_TO_SIGN_LIST`. Re-sign those files **in place** (not the copies in
`$BITRISE_DEPLOY_DIR`), then publish with a second run of this Step in `upload_only` mode:

```yaml
- shorebird-release@2:
    inputs:
    - release_mode: build_only
# ... re-sign the files listed in $SHOREBIRD_RELEASE_FILES_TO_SIGN_LIST in place ...
- shorebird-release@2:
    inputs:
    - release_mode: upload_only
    - release_manifest_list: $SHOREBIRD_RELEASE_MANIFEST_PATH_LIST
```

To publish from another workflow or machine, also set **Export directory**: Shorebird copies the
manifest and every file it lists there (into `ios/` and `android/` subdirectories when **Platform** is
`both`). Carry that directory over (e.g. as a build artifact), sign the files inside it, and point
**Release manifests** at it - `upload_only` only needs the Shorebird API token, not the project or
Flutter.

### Caching

This Step doesn't cache anything itself. Use Bitrise's
[key-based caching](https://docs.bitrise.io/en/bitrise-ci/dependencies-and-caching/dependencies-and-caching-overview#key-based-caching)
Steps around it instead:
- **Restore Dart Cache** / **Save Dart Cache** for pub packages
- **Restore Gradle Cache** / **Save Gradle Cache** for Android builds
- **Restore Cocoapods Cache** / **Save Cocoapods Cache** for iOS builds
- **Restore Cache** / **Save Cache** for the Shorebird CLI itself (`~/.shorebird`) - optional: since
  Shorebird CLI 1.6.15x a fresh install downloads a small prebuilt CLI and only the Flutter version your
  release builds with, so caching it saves much less time than it used to.

When `~/.shorebird` is restored, the Step runs `shorebird upgrade` instead of re-running the Shorebird
install script, and exports the installed CLI's git revision as `SHOREBIRD_CLI_REVISION`. Include it in
the Save Cache key so the cache is refreshed whenever Shorebird updates:

```yaml
- restore-cache@3:
    inputs:
    - key: shorebird-{{ .OS }}-{{ .Arch }}-
- shorebird-release@2: {}
- save-cache@1:
    inputs:
    - key: shorebird-{{ .OS }}-{{ .Arch }}-{{ getenv "SHOREBIRD_CLI_REVISION" }}
    - paths: ~/.shorebird
    - is_key_unique: "true"
```

Restore Cache's key acts as a prefix, so it restores the most recently saved Shorebird cache.

### Building a smaller Android APK for one architecture

By default, three Android ABIs are compiled (`arm`, `arm64`, `x86_64`). Use **Android target platform(s)**
to restrict this to one or more specific architectures. Note this only applies to `release` - patches
never need it.

### Signing issues

If you hit iOS provisioning/certificate errors: for local builds, enable "Automatically manage signing"
in Xcode's Signing & Capabilities tab. For CI, set up an `ExportOptions.plist` describing your export
method, provisioning profiles, signing certificate, signing style, and team ID, and point **Export options
plist path** at it.

### Side-loading and MDM

Shorebird doesn't require App Store or Play Store publishing - it works with side-loading and MDM
distribution on Android (and enterprise iOS programs work similarly). Set **Android artifact type** to
`apk` to produce a directly installable `.apk` instead of an `.aab`.

### Managing releases after publishing

This Step only creates new releases. To list, inspect, or delete existing releases, use the
`shorebird releases` CLI commands directly, or the [Shorebird console](https://console.shorebird.dev).
Deleting a release from the console is irreversible and removes all of its patches.

### Configuring the Step
1. In **Project Location** the root directory of your Flutter project is automatically filled out. It must
   contain a `shorebird.yaml` (created by running `shorebird init` locally and committing the result) -
   this Step fails fast with a clear error if it's missing.
2. Set **Shorebird API token** to a Shorebird Console API key (starts with `sb_api_`), stored as a
   Bitrise Secret.
3. Select **Platform**, leave **Flutter version** empty (or pin one explicitly, or pin `flutter_version`
   in `shorebird.yaml`).
4. For Android, pick **Android artifact type** and adjust **Android output pattern** if your build output
   goes somewhere non-default.
5. For iOS, configure **Codesign iOS build?**, **Export method**, and **Export options plist path** as
   needed, and adjust **iOS output pattern** if needed.

### Useful links
- [Shorebird](https://shorebird.dev)
- [Creating a release](https://docs.shorebird.dev/code-push/release/)
- [Managing releases](https://docs.shorebird.dev/code-push/release/#manage-releases)
- [Code signing](https://devcenter.bitrise.io/code-signing/code-signing-index/)

</details>

## 🧩 Get started

Add this step directly to your workflow in the [Bitrise Workflow Editor](https://docs.bitrise.io/en/bitrise-ci/workflows-and-pipelines/steps/adding-steps-to-a-workflow.html).

You can also run this step directly with [Bitrise CLI](https://github.com/bitrise-io/bitrise).

### Examples

Create a release for iOS and Android. Flutter must be installed by an earlier Step, and `SHOREBIRD_TOKEN`
is a Secret holding a Shorebird Console API key:

```yaml
steps:
- git-clone@8: {}
- flutter-installer@0: {}
- git::https://github.com/uptech/bitrise-step-shorebird-release.git@2.1.0:
    inputs:
    - shorebird_token: $SHOREBIRD_TOKEN
```

Create an Android App Bundle for one flavor, using the Bitrise build number:

```yaml
- git::https://github.com/uptech/bitrise-step-shorebird-release.git@2.1.0:
    inputs:
    - shorebird_token: $SHOREBIRD_TOKEN
    - platform: android
    - android_output_type: appbundle
    - flavor: prod
    - build_number: $BITRISE_BUILD_NUMBER
```

Check that a release builds without publishing it, for example on pull requests:

```yaml
- git::https://github.com/uptech/bitrise-step-shorebird-release.git@2.1.0:
    inputs:
    - shorebird_token: $SHOREBIRD_TOKEN
    - dry_run: "true"
```

Build the release, re-sign it, then publish it:

```yaml
- git::https://github.com/uptech/bitrise-step-shorebird-release.git@2.1.0:
    inputs:
    - shorebird_token: $SHOREBIRD_TOKEN
    - release_mode: build_only
# Re-sign the files listed in $SHOREBIRD_RELEASE_FILES_TO_SIGN_LIST in place here.
- git::https://github.com/uptech/bitrise-step-shorebird-release.git@2.1.0:
    inputs:
    - shorebird_token: $SHOREBIRD_TOKEN
    - release_mode: upload_only
```


## ⚙️ Configuration

<details>
<summary>Inputs</summary>

| Key | Description | Flags | Default |
| --- | --- | --- | --- |
| `project_location` | The root dir of your Flutter project. Must contain a `shorebird.yaml` (created by running `shorebird init` locally and committing the result) - the Step fails with a clear error if it's missing. | required | `$BITRISE_SOURCE_DIR` |
| `shorebird_token` | Exported as the `SHOREBIRD_TOKEN` env var before invoking the Shorebird CLI. The Step fails fast if this is empty or isn't an API key (API keys start with `sb_api_`; legacy `shorebird login:ci` tokens are no longer accepted by the Shorebird CLI).  Create an API key in the Shorebird Console under Account -> API Keys, store it as a Bitrise Secret (mark it sensitive), and reference it here, e.g. `$SHOREBIRD_TOKEN`. | required, sensitive |  |
| `platform` | The selected platform will be released, or both iOS and Android if you select both. Releasing for iOS requires a macOS runner. | required | `both` |
| `release_mode` | - `build_and_upload`: build the release and publish it to Shorebird. - `build_only`: build and check the release but don't publish it. Maps to `--no-upload`. Shorebird   writes a release manifest (exported as `SHOREBIRD_RELEASE_MANIFEST_PATH_LIST`) for a later   `upload_only` run to publish, e.g. after re-signing the files listed in   `SHOREBIRD_RELEASE_FILES_TO_SIGN_LIST`. - `upload_only`: publish releases a `build_only` run built, from **Release manifests**. Maps to   `--upload-from`. Nothing is built, so build inputs are ignored - only **Patch groups** applies.  See "Building now, publishing later" above. | required | `build_and_upload` |
| `export_dir` | Maps to `--export-dir`. Only used with **Release mode** `build_only`. Must be a new or empty directory. When **Platform** is `both`, each platform is exported to its own `ios/` or `android/` subdirectory, since Shorebird exports one platform per directory. |  |  |
| `release_manifest_list` | Each line is published with its own `shorebird release --upload-from=<path>`. Defaults to the `SHOREBIRD_RELEASE_MANIFEST_PATH_LIST` output of an earlier `build_only` run of this Step in the same workflow. Only used with **Release mode** `upload_only`. |  | `$SHOREBIRD_RELEASE_MANIFEST_PATH_LIST` |
| `flutter_version` | Maps to `--flutter-version`. Accepts a version (`3.50.4`), a `major.minor` prefix (`3.50`), a Flutter commit, or `system`, `fvm` or `latest`. Shorebird manages its own private Flutter cache under `~/.shorebird`, independent of any system-installed Flutter.  Leaving this empty uses the top-level `flutter_version` pinned in `shorebird.yaml`, if there is one. Otherwise the Step auto-detects the version of the system Flutter already on `PATH` (via `flutter --version --machine`) and passes that value through. If Flutter isn't installed/found on `PATH` at all in that case, the Step fails with a clear error - a Flutter Install (or FVM) Step **must** run before this Step. |  |  |
| `flavor` | Maps to `--flavor`. |  |  |
| `target` | Maps to `-t`/`--target`, e.g. `lib/main_prod.dart`. |  |  |
| `build_name` | Maps to `--build-name`. |  |  |
| `build_number` | Maps to `--build-number`, e.g. `$BITRISE_BUILD_NUMBER`. |  |  |
| `dry_run` | Maps to `-n`/`--dry-run`. | required | `false` |
| `obfuscate` | Maps to `--obfuscate`. | required | `false` |
| `split_debug_info` | Maps to `--split-debug-info=<dir>`. |  |  |
| `dart_define_list` | Separate multiple defines with a newline, e.g.: ``` API_URL=https://example.com ENABLE_FOO=true ``` |  |  |
| `dart_define_file_list` | Separate multiple file paths with a newline. |  |  |
| `patch_signing` | `true` (the Shorebird CLI default) embeds a key Shorebird manages for your organization, or your own key if **Public key path** is set. `false` maps to `--no-patch-signing`, building a release whose patches are unsigned - refused if your Shorebird enterprise requires patch signing. See "Patch signing" above. | required | `true` |
| `public_key_path` | Maps to `--public-key-path`. Path to the PEM public key to embed in the release. Can't be combined with **Patch signing?** set to `false`. To produce the key with a command instead, pass `--public-key-cmd=...` in **Additional parameters**. |  |  |
| `patch_group_list` | Maps to repeated `--patch-group` flags. Patch groups let `shorebird patch` and the `shorebird patches` commands act on every active release in a group at once. Can't be used with **Release mode** `build_only` - set it on the `upload_only` run instead. |  |  |
| `native_cache` | Maps to `--native-cache`. Ignored by Shorebird on Flutter versions that don't support it. | required | `false` |
| `additional_params` | Appended directly to the `shorebird release` invocation. Use this for advanced/rarely-needed flags this Step doesn't have a dedicated input for, e.g. `--public-key-cmd=...`. |  |  |
| `ios_codesign` | Maps to --codesign (true) / --no-codesign (false) | required | `true` |
| `ios_codesign_identity` | Override codesign identity in .flutter_settings. |  |  |
| `ios_export_method` | Maps to `--export-method`. | required | `app-store` |
| `ios_export_options_plist` | Maps to `--export-options-plist`. See "Signing issues" above. |  |  |
| `ios_additional_params` | Raw `flutter build` args, appended after a literal `--` separator to the iOS invocation. |  | `--release` |
| `ios_output_pattern` | Separate multiple patterns with a newline. | required | `*build/ios/ipa/*.ipa` |
| `android_output_type` | apk maps to --artifact=apk (default), appbundle maps to --artifact=aab. | required | `apk` |
| `android_target_platform_list` | Maps to `--target-platform`. Separate multiple values with a newline. See "Building a smaller Android APK for one architecture" above. |  |  |
| `android_additional_params` | Raw `flutter build` args, appended after a literal `--` separator to the Android invocation. |  | `--release` |
| `android_output_pattern` | Separate multiple patterns with a newline. Only the selected **Android artifact type** is exported, even if the pattern matches both apk and aab files. | required | `*build/app/outputs/apk/*/*.apk *build/app/outputs/bundle/*/*.aab` |
| `is_debug_mode` | If debug mode is enabled, the step will print verbose logs | required | `false` |
</details>

<details>
<summary>Outputs</summary>

| Environment Variable | Description |
| --- | --- |
| `BITRISE_APK_PATH` | The created .apk file's path. |
| `BITRISE_APK_PATH_LIST` | All created .apk file paths, separated by \|. |
| `BITRISE_AAB_PATH` | Path of the generated (and copied) AAB file - after filtering. |
| `BITRISE_AAB_PATH_LIST` | List of the generated (and copied) AAB file paths - after filtering, separated by \|. |
| `BITRISE_IPA_PATH` | The created .ipa file's path. |
| `SHOREBIRD_CLI_REVISION` | Git revision of the Shorebird CLI used for the release. Changes with every Shorebird update, so use it in a Save Cache key for `~/.shorebird` - see "Caching" above. |
| `SHOREBIRD_RELEASE_VERSION` | The release version, e.g. `1.2.3+4`, read from the Shorebird CLI's `--json` output. If that can't be parsed, it's best-effort scraped from the CLI's logs, and may be empty. |
| `SHOREBIRD_RELEASE_ID` | The ID of the published Shorebird release. Empty for dry runs and build_only. |
| `SHOREBIRD_RELEASE_FLUTTER_VERSION` | The Flutter version the published release was built with. Empty for dry runs and build_only. |
| `SHOREBIRD_RELEASE_MANIFEST_PATH_LIST` | build_only only. Newline-separated release manifest paths, for an upload_only run to publish. |
| `SHOREBIRD_RELEASE_FILES_TO_SIGN_LIST` | build_only only. Newline-separated paths of the built files to re-sign in place before publishing. |
</details>

## 🙋 Contributing

We welcome [pull requests](https://github.com/uptech/bitrise-step-shorebird-release/pulls) and [issues](https://github.com/uptech/bitrise-step-shorebird-release/issues) against this repository.

For pull requests, work on your changes in a forked repository and use the Bitrise CLI to [run step tests locally](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/running-your-first-local-build-with-the-cli.html).

Learn more about developing steps:

- [Create your own step](https://docs.bitrise.io/en/bitrise-ci/workflows-and-pipelines/developing-your-own-bitrise-step/developing-a-new-step.html)
