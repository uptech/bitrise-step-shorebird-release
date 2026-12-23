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
