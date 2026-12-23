package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bitrise-io/go-steputils/stepconf"
	"github.com/bitrise-io/go-steputils/tools"
	"github.com/bitrise-io/go-utils/log"
	"github.com/bitrise-io/go-utils/pathutil"
)

type config struct {
	ProjectLocation string          `env:"project_location,dir"`
	ShorebirdToken  stepconf.Secret `env:"shorebird_token"`
	IsDebugMode     bool            `env:"is_debug_mode,opt[true,false]"`

	Platform              string   `env:"platform,opt[both,ios,android]"`
	FlutterVersion        string   `env:"flutter_version"`
	Flavor                string   `env:"flavor"`
	Target                string   `env:"target"`
	BuildName             string   `env:"build_name"`
	BuildNumber           string   `env:"build_number"`
	DartDefines           []string `env:"dart_define_list,multiline"`
	DartDefineFiles       []string `env:"dart_define_file_list,multiline"`
	Obfuscate             bool     `env:"obfuscate,opt[true,false]"`
	SplitDebugInfo        string   `env:"split_debug_info"`
	DryRun                bool     `env:"dry_run,opt[true,false]"`
	AdditionalParams      string   `env:"additional_params"`
	AndroidTargetPlatform []string `env:"android_target_platform_list,multiline"`
	PatchGroups           []string `env:"patch_group_list,multiline"`
	NativeCache           bool     `env:"native_cache,opt[true,false]"`
	PatchSigning          bool     `env:"patch_signing,opt[true,false]"`
	PublicKeyPath         string   `env:"public_key_path"`

	ReleaseMode      string   `env:"release_mode,opt[build_and_upload,build_only,upload_only]"`
	ExportDir        string   `env:"export_dir"`
	ReleaseManifests []string `env:"release_manifest_list,multiline"`

	IOSCodesign           bool     `env:"ios_codesign,opt[true,false]"`
	IOSCodesignIdentity   string   `env:"ios_codesign_identity"`
	IOSExportMethod       string   `env:"ios_export_method,opt[app-store,ad-hoc,development,enterprise]"`
	IOSExportOptionsPlist string   `env:"ios_export_options_plist"`
	IOSAdditionalParams   string   `env:"ios_additional_params"`
	IOSOutputPattern      []string `env:"ios_output_pattern,multiline"`

	AndroidOutputType       string   `env:"android_output_type,opt[apk,appbundle]"`
	AndroidAdditionalParams string   `env:"android_additional_params"`
	AndroidOutputPattern    []string `env:"android_output_pattern,multiline"`
}

const (
	releaseModeBuildAndUpload = "build_and_upload"
	releaseModeBuildOnly      = "build_only"
	releaseModeUploadOnly     = "upload_only"

	shorebirdAPIKeyPrefix = "sb_api_"
)

// validateConfig catches input combinations the Shorebird CLI would refuse, before spending time on a
// Flutter build.
func validateConfig(cfg config) error {
	token := string(cfg.ShorebirdToken)
	if token == "" {
		return fmt.Errorf("shorebird_token is empty. Set the 'Shorebird API token' input to a Shorebird Console API key (Account > API Keys), stored as a Bitrise Secret")
	}
	if !strings.HasPrefix(token, shorebirdAPIKeyPrefix) {
		return fmt.Errorf("shorebird_token is not a Shorebird API key (API keys start with %s). Legacy `shorebird login:ci` tokens are no longer accepted - create an API key in the Shorebird Console (Account > API Keys) and store it as a Bitrise Secret", shorebirdAPIKeyPrefix)
	}
	if !cfg.PatchSigning && cfg.PublicKeyPath != "" {
		return fmt.Errorf("patch_signing is false but public_key_path is set - a release can't be both unsigned and signed with your key")
	}

	switch cfg.ReleaseMode {
	case releaseModeBuildOnly:
		if cfg.DryRun {
			return fmt.Errorf("dry_run can't be combined with release_mode: build_only")
		}
		if len(cfg.PatchGroups) > 0 {
			return fmt.Errorf("patch_group_list requires publishing the release - set it on the upload_only run instead of build_only")
		}
	case releaseModeUploadOnly:
		if len(cfg.ReleaseManifests) == 0 {
			return fmt.Errorf("release_mode is upload_only but release_manifest_list is empty - set it to the manifest(s) (or export directories) a build_only run produced, e.g. $SHOREBIRD_RELEASE_MANIFEST_PATH_LIST")
		}
		if cfg.DryRun {
			return fmt.Errorf("dry_run can't be combined with release_mode: upload_only")
		}
	default:
		if cfg.ExportDir != "" {
			return fmt.Errorf("export_dir is only used with release_mode: build_only")
		}
	}
	return nil
}

func failf(msg string, args ...interface{}) {
	log.Errorf(msg, args...)
	os.Exit(1)
}

func main() {
	var cfg config
	if err := stepconf.Parse(&cfg); err != nil {
		failf("Process config: failed to parse input: %s", err)
	}
	stepconf.Print(cfg)
	log.SetEnableDebugLog(cfg.IsDebugMode)

	projectLocationAbs, err := filepath.Abs(cfg.ProjectLocation)
	if err != nil {
		failf("Process config: failed to get absolute project path of %s: %s", cfg.ProjectLocation, err)
	}

	exist, err := pathutil.IsDirExists(projectLocationAbs)
	if err != nil {
		failf("Process config: failed to check if project path exists: %s", err)
	} else if !exist {
		failf("Process config: project path does not exist")
	}

	if err := validateConfig(cfg); err != nil {
		failf("Process config: %s", err)
	}
	if err := os.Setenv("SHOREBIRD_TOKEN", string(cfg.ShorebirdToken)); err != nil {
		failf("Process config: failed to set SHOREBIRD_TOKEN env var: %s", err)
	}
	if err := os.Setenv("CI", "true"); err != nil {
		failf("Process config: failed to set CI env var: %s", err)
	}

	fmt.Println()
	log.Infof("Ensuring Shorebird CLI is installed")
	shorebirdBin, err := ensureShorebirdCLI()
	if err != nil {
		failf("Run: failed to install/locate Shorebird CLI: %s", err)
	}

	if rev, err := shorebirdRevision(shorebirdBin); err != nil {
		log.Warnf("Failed to determine shorebird CLI revision: %s", err)
	} else if err := tools.ExportEnvironmentWithEnvman("SHOREBIRD_CLI_REVISION", rev); err != nil {
		log.Warnf("Failed to export SHOREBIRD_CLI_REVISION: %s", err)
	} else {
		log.Donef("- SHOREBIRD_CLI_REVISION: %s", rev)
	}

	var results []releaseResult
	if cfg.ReleaseMode == releaseModeUploadOnly {
		results = uploadReleases(cfg, shorebirdBin, projectLocationAbs)
	} else {
		results = buildReleases(cfg, shorebirdBin, projectLocationAbs)
	}
	exportReleaseOutputs(results)
}

// resolveFlutterVersion returns the value to pass as --flutter-version, or "" to let Shorebird use the
// flutter_version pinned in shorebird.yaml.
func resolveFlutterVersion(cfg config, projectLocation string) (string, error) {
	if cfg.FlutterVersion != "" {
		return cfg.FlutterVersion, nil
	}

	pin, err := shorebirdYamlFlutterVersion(projectLocation)
	if err != nil {
		return "", err
	}
	if pin != "" {
		log.Donef("- Using flutter_version %s pinned in shorebird.yaml", pin)
		return "", nil
	}

	flutterVersion, err := detectFlutterVersion()
	if err != nil {
		return "", err
	}
	log.Donef("- Detected Flutter version: %s", flutterVersion)
	return flutterVersion, nil
}

// buildReleases runs `shorebird release` for each selected platform, publishing the release
// (build_and_upload) or only building it and writing its manifest (build_only), and exports the built
// artifacts.
func buildReleases(cfg config, shorebirdBin, projectLocation string) []releaseResult {
	if err := verifyShorebirdProject(projectLocation); err != nil {
		failf("Process config: %s", err)
	}

	if cfg.ExportDir != "" {
		exportDirAbs, err := filepath.Abs(cfg.ExportDir)
		if err != nil {
			failf("Process config: failed to get absolute path of export_dir %s: %s", cfg.ExportDir, err)
		}
		cfg.ExportDir = exportDirAbs
	}

	fmt.Println()
	log.Infof("Resolving Flutter version")
	flutterVersion, err := resolveFlutterVersion(cfg, projectLocation)
	if err != nil {
		failf("Process config: %s", err)
	}

	if cfg.Platform == "ios" || cfg.Platform == "both" {
		if err := prepareIOSCodesign(cfg); err != nil {
			failf("Run: %s", err)
		}
	}

	var results []releaseResult
	for _, spec := range platformSpecs(cfg) {
		if !spec.buildable(cfg.Platform) {
			continue
		}

		args, err := buildReleaseArgs(cfg, spec, flutterVersion)
		if err != nil {
			failf("Process config: failed to build shorebird arguments for %s: %s", spec.displayName, err)
		}

		fmt.Println()
		log.Infof("Shorebird release: %s", spec.displayName)
		stdout, stderr, err := runShorebirdCommand(shorebirdBin, projectLocation, args)
		if err != nil {
			failf("Run: shorebird release failed for %s: %s", spec.displayName, err)
		}
		results = append(results, releaseResultFrom(stdout, stderr, projectLocation, exportDirFor(cfg, spec) != ""))

		fmt.Println()
		log.Infof("Export %s artifact", spec.displayName)

		artifacts, err := findArtifacts(projectLocation, spec.outputPathPatterns)
		if err != nil {
			failf("Export outputs: failed to find artifacts: %s", err)
		}
		if len(artifacts) < 1 {
			failf(`Export outputs: artifact path pattern (%s) did not match any artifacts on the path (%s).
Check that the output pattern and 'Project Location' are correct.`, spec.outputPathPatterns, projectLocation)
		}

		if err := exportArtifacts(cfg, spec, artifacts); err != nil {
			failf("Export outputs: failed to export %s artifacts: %s", spec.displayName, err)
		}
	}
	return results
}

// uploadReleases publishes releases built earlier in build_only mode, one `shorebird release
// --upload-from` per manifest. No Flutter or shorebird.yaml is needed: the build is fixed in the manifest.
func uploadReleases(cfg config, shorebirdBin, projectLocation string) []releaseResult {
	var results []releaseResult
	for _, manifest := range cfg.ReleaseManifests {
		manifestAbs, err := filepath.Abs(manifest)
		if err != nil {
			failf("Process config: failed to get absolute path of release manifest %s: %s", manifest, err)
		}

		fmt.Println()
		log.Infof("Shorebird release: upload %s", manifestAbs)
		stdout, stderr, err := runShorebirdCommand(shorebirdBin, projectLocation, buildUploadArgs(cfg, manifestAbs))
		if err != nil {
			failf("Run: shorebird release --upload-from failed for %s: %s", manifestAbs, err)
		}
		results = append(results, releaseResultFrom(stdout, stderr, projectLocation, false))
	}
	return results
}

// releaseResultFrom reads a release's result from the CLI's --json envelope, falling back to scraping the
// release version out of its human-readable output if the envelope can't be parsed.
func releaseResultFrom(stdout, stderr, dir string, exported bool) releaseResult {
	res, err := parseReleaseEnvelope(stdout, dir, exported)
	if err != nil {
		log.Warnf("Failed to read the Shorebird CLI's JSON output, falling back to parsing its logs: %s", err)
		res.releaseVersion = parseShorebirdOutput(stderr)
	}
	return res
}

// exportReleaseOutputs exports the Step's release outputs. When several platforms were released, the
// scalar outputs come from the last one (they share one release version).
func exportReleaseOutputs(results []releaseResult) {
	var releaseID, releaseVersion, flutterVersion string
	var manifests, filesToSign []string
	for _, res := range results {
		if res.releaseID != "" {
			releaseID = res.releaseID
		}
		if res.releaseVersion != "" {
			releaseVersion = res.releaseVersion
		}
		if res.flutterVersion != "" {
			flutterVersion = res.flutterVersion
		}
		for _, m := range res.manifests {
			manifests = append(manifests, m.path)
			filesToSign = append(filesToSign, m.filesToSign...)
		}
	}

	fmt.Println()
	log.Infof("Export Shorebird release outputs")
	exportOutput("SHOREBIRD_RELEASE_VERSION", releaseVersion)
	exportOutput("SHOREBIRD_RELEASE_ID", releaseID)
	exportOutput("SHOREBIRD_RELEASE_FLUTTER_VERSION", flutterVersion)
	exportOutput("SHOREBIRD_RELEASE_MANIFEST_PATH_LIST", strings.Join(manifests, "\n"))
	exportOutput("SHOREBIRD_RELEASE_FILES_TO_SIGN_LIST", strings.Join(filesToSign, "\n"))
}

func exportOutput(name, value string) {
	if value == "" {
		log.Debugf("- %s: not available", name)
		return
	}
	if err := tools.ExportEnvironmentWithEnvman(name, value); err != nil {
		log.Warnf("Failed to export %s: %s", name, err)
		return
	}
	log.Donef("- %s: %s", name, strings.ReplaceAll(value, "\n", "|"))
}
