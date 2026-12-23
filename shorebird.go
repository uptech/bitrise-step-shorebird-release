package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/bitrise-io/go-utils/command"
	"github.com/bitrise-io/go-utils/log"
	"gopkg.in/yaml.v3"
)

const shorebirdInstallScript = `curl --proto '=https' --tlsv1.2 -sSf https://raw.githubusercontent.com/shorebirdtech/install/main/install.sh | bash`

func shorebirdBinPath() string {
	return filepath.Join(os.Getenv("HOME"), ".shorebird", "bin", "shorebird")
}

// ensureShorebirdCLI returns a path to a working shorebird binary, either already on PATH, restored
// from a Bitrise cache (~/.shorebird, when a Restore Cache Step restored it from a previous run), or
// freshly installed via Shorebird's official install script.
func ensureShorebirdCLI() (string, error) {
	if p, err := exec.LookPath("shorebird"); err == nil {
		log.Donef("- Using shorebird CLI already on PATH: %s", p)
		return p, nil
	}

	binPath := shorebirdBinPath()
	if fi, err := os.Stat(binPath); err == nil && !fi.IsDir() {
		log.Donef("- Using cached shorebird CLI at %s", binPath)
		upgradeShorebirdCLI(binPath)
		return binPath, nil
	}

	log.Printf("Shorebird CLI not found, installing...")
	cmd := command.New("bash", "-c", shorebirdInstallScript).SetStdout(os.Stdout).SetStderr(os.Stderr)
	log.Donef("$ %s", cmd.PrintableCommandArgs())
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("install shorebird CLI: %w", err)
	}

	if _, err := os.Stat(binPath); err != nil {
		return "", fmt.Errorf("shorebird binary not found at %s after install: %w", binPath, err)
	}
	log.Donef("- Installed shorebird CLI at %s", binPath)
	return binPath, nil
}

// upgradeShorebirdCLI brings a Shorebird CLI restored from cache up to date, so a cached install picks up
// new Shorebird releases just like a fresh install would. Failures are non-fatal: the cached version still
// works, it's just not the latest.
func upgradeShorebirdCLI(binPath string) {
	log.Printf("Upgrading cached shorebird CLI...")
	cmd := command.New(binPath, "upgrade").SetStdout(os.Stdout).SetStderr(os.Stderr)
	log.Donef("$ %s", cmd.PrintableCommandArgs())
	if err := cmd.Run(); err != nil {
		log.Warnf("Failed to upgrade shorebird CLI, continuing with the cached version: %s", err)
	}
}

// shorebirdRevision returns the git commit the Shorebird install is checked out at (Shorebird's install
// script clones the shorebird repo, with the binary at <root>/bin/shorebird). It changes with every
// Shorebird update, so it's exported for use in cache keys.
func shorebirdRevision(shorebirdBin string) (string, error) {
	resolved, err := filepath.EvalSymlinks(shorebirdBin)
	if err != nil {
		return "", fmt.Errorf("resolve shorebird binary path: %w", err)
	}
	root := filepath.Dir(filepath.Dir(resolved))

	out, err := command.New("git", "-C", root, "rev-parse", "HEAD").RunAndReturnTrimmedOutput()
	if err != nil {
		return "", fmt.Errorf("get git revision of %s: %s: %w", root, out, err)
	}
	return out, nil
}

// verifyShorebirdProject checks that a shorebird.yaml exists at the project root, failing fast with a
// clear, actionable error message otherwise (shorebird release would fail anyway, but with a less helpful
// message).
func verifyShorebirdProject(projectLocation string) error {
	shorebirdYamlPath := filepath.Join(projectLocation, "shorebird.yaml")
	if _, err := os.Stat(shorebirdYamlPath); err != nil {
		return fmt.Errorf("shorebird.yaml not found in %s. Run `shorebird init` locally and commit the generated shorebird.yaml to your repo before using this Step", projectLocation)
	}
	return nil
}

type flutterVersionMachine struct {
	FrameworkVersion string `json:"frameworkVersion"`
}

// detectFlutterVersion returns the version of the Flutter SDK already installed on PATH, so a release
// build can be pinned to it via --flutter-version. Fails with a clear, actionable error message if
// Flutter isn't installed at all.
func detectFlutterVersion() (string, error) {
	if _, err := exec.LookPath("flutter"); err != nil {
		return "", fmt.Errorf("Flutter is not installed / not on PATH. This step requires Flutter to already be installed (e.g. via the Flutter Installer step or FVM) before it runs - it MUST be set up in a prior step")
	}

	out, err := command.New("flutter", "--version", "--machine").RunAndReturnTrimmedOutput()
	if err != nil {
		return "", fmt.Errorf("run `flutter --version --machine`: %w", err)
	}

	var v flutterVersionMachine
	if err := json.Unmarshal([]byte(out), &v); err != nil || v.FrameworkVersion == "" {
		return "", fmt.Errorf("parse `flutter --version --machine` output: %w", err)
	}
	return v.FrameworkVersion, nil
}

// shorebirdYamlFlutterVersion returns the top-level flutter_version pinned in the project's shorebird.yaml,
// or "" if there is none. It's read as the text written (so `3.40` stays "3.40", not the float 3.4),
// matching how the Shorebird CLI reads it.
func shorebirdYamlFlutterVersion(projectLocation string) (string, error) {
	content, err := os.ReadFile(filepath.Join(projectLocation, "shorebird.yaml"))
	if err != nil {
		return "", err
	}
	var doc struct {
		FlutterVersion string `yaml:"flutter_version"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return "", fmt.Errorf("parse shorebird.yaml: %w", err)
	}
	return strings.TrimSpace(doc.FlutterVersion), nil
}

// runShorebirdCommand runs the shorebird CLI with the given args, streaming stdout/stderr live to the
// console while also capturing each stream separately. Under `--json`, stdout carries only the JSON
// envelope and all human-readable progress output goes to stderr.
func runShorebirdCommand(shorebirdBin, dir string, args []string) (stdout, stderr string, err error) {
	var outBuf, errBuf bytes.Buffer
	cmd := command.New(shorebirdBin, args...).
		SetDir(dir).
		SetStdout(io.MultiWriter(os.Stdout, &outBuf)).
		SetStderr(io.MultiWriter(os.Stderr, &errBuf))

	log.Donef("$ %s", cmd.PrintableCommandArgs())
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// releaseEnvelope is the `shorebird --json release` output. Its data holds `releases` when a release was
// published, `manifests` with --no-upload, or `dry_run` and `release_version` for a dry run.
type releaseEnvelope struct {
	Status string `json:"status"`
	Data   struct {
		DryRun         bool   `json:"dry_run"`
		ReleaseVersion string `json:"release_version"`
		Releases       []struct {
			ID             int    `json:"id"`
			Version        string `json:"version"`
			FlutterVersion string `json:"flutter_version"`
		} `json:"releases"`
		Manifests []struct {
			Platform       string   `json:"platform"`
			ReleaseVersion string   `json:"release_version"`
			Path           string   `json:"path"`
			FilesToSign    []string `json:"files_to_sign"`
		} `json:"manifests"`
	} `json:"data"`
}

// releaseManifest is a release built with --no-upload, with paths resolved to absolute ones.
type releaseManifest struct {
	path        string
	filesToSign []string
}

type releaseResult struct {
	releaseID      string
	releaseVersion string
	flutterVersion string
	manifests      []releaseManifest
}

// parseReleaseEnvelope parses the JSON envelope `shorebird --json release` writes to stdout. Relative
// manifest paths are resolved against dir (the directory the CLI ran in); files to sign are listed relative
// to the project for a build left in place, and relative to the manifest's own directory for an export.
func parseReleaseEnvelope(stdout, dir string, exported bool) (releaseResult, error) {
	var env releaseEnvelope
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &env); err != nil {
		return releaseResult{}, fmt.Errorf("parse shorebird JSON output: %w", err)
	}
	if env.Status != "success" {
		return releaseResult{}, fmt.Errorf("shorebird JSON output has status %q", env.Status)
	}

	var res releaseResult
	if env.Data.DryRun {
		res.releaseVersion = env.Data.ReleaseVersion
	}
	if n := len(env.Data.Releases); n > 0 {
		r := env.Data.Releases[n-1]
		res.releaseID = strconv.Itoa(r.ID)
		res.releaseVersion = r.Version
		res.flutterVersion = r.FlutterVersion
	}
	for _, m := range env.Data.Manifests {
		path := absUnder(dir, m.Path)
		base := dir
		if exported {
			base = filepath.Dir(path)
		}
		manifest := releaseManifest{path: path}
		for _, f := range m.FilesToSign {
			manifest.filesToSign = append(manifest.filesToSign, absUnder(base, f))
		}
		res.manifests = append(res.manifests, manifest)
		res.releaseVersion = m.ReleaseVersion
	}
	return res, nil
}

func absUnder(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

var (
	ansiRe           = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	releaseVersionRe = regexp.MustCompile(`(?i)Release Version:\s*(\S+)`)
)

// parseShorebirdOutput best-effort scrapes a release version out of the Shorebird CLI's human-readable
// output. It's only a fallback for when the --json envelope can't be parsed, so callers must treat an empty
// result as "not found", never as an error.
func parseShorebirdOutput(stdout string) (releaseVersion string) {
	clean := ansiRe.ReplaceAllString(stdout, "")
	if m := releaseVersionRe.FindStringSubmatch(clean); len(m) == 2 {
		releaseVersion = strings.TrimSpace(m[1])
	}
	return
}
