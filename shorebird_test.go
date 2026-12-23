package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseShorebirdOutput(t *testing.T) {
	tests := []struct {
		name           string
		stdout         string
		wantReleaseVer string
	}{
		{
			name:           "release version with ansi colors and emoji",
			stdout:         "Some build logs...\n\x1b[36m📦 Release Version: 1.2.3\x1b[0m\nDone",
			wantReleaseVer: "1.2.3",
		},
		{
			name:   "no match returns empty, never errors",
			stdout: "nothing useful here",
		},
		{
			// Real stdout/stderr captured from a live `shorebird release android` run: the CLI's
			// progress spinner prints "Starting <task>..." then "Done <task result>" on completion,
			// with a build-metadata version (contains a literal "+").
			name:           "real release progress spinner output",
			stdout:         "Starting Determining release version...\nDone Release version: 9.25.0+509\nStarting Fetching releases...\nDone Fetching releases\n",
			wantReleaseVer: "9.25.0+509",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rv := parseShorebirdOutput(tt.stdout)
			assert.Equal(t, tt.wantReleaseVer, rv)
		})
	}
}

func TestBuildReleaseArgs_Android(t *testing.T) {
	cfg := config{
		DartDefines:       []string{"API_URL=https://example.com", "ENABLE_FOO=true"},
		AndroidOutputType: "appbundle",
		IOSCodesign:       true,
		PatchSigning:      true,
	}
	spec := platformSpec{displayName: "Android", platformArg: "android"}

	args, err := buildReleaseArgs(cfg, spec, "3.24.3")
	require.NoError(t, err)

	assert.Equal(t, []string{
		"--json", "release", "android",
		"--dart-define=API_URL=https://example.com",
		"--dart-define=ENABLE_FOO=true",
		"--flutter-version=3.24.3",
		"--artifact=aab",
	}, args)
}

func TestBuildReleaseArgs_AndroidTargetPlatform(t *testing.T) {
	cfg := config{
		AndroidOutputType:     "apk",
		AndroidTargetPlatform: []string{"android-arm64"},
		PatchSigning:          true,
	}
	spec := platformSpec{displayName: "Android", platformArg: "android"}

	args, err := buildReleaseArgs(cfg, spec, "")
	require.NoError(t, err)

	assert.Equal(t, []string{
		"--json", "release", "android",
		"--artifact=apk",
		"--target-platform=android-arm64",
	}, args)
}

func TestBuildReleaseArgs_IOS(t *testing.T) {
	cfg := config{
		IOSCodesign:           false,
		IOSExportMethod:       "app-store",
		IOSExportOptionsPlist: "ios/ExportOptions.plist",
		PatchSigning:          true,
	}
	spec := platformSpec{displayName: "iOS", platformArg: "ios"}

	args, err := buildReleaseArgs(cfg, spec, "")
	require.NoError(t, err)

	assert.Equal(t, []string{
		"--json", "release", "ios",
		"--no-codesign",
		"--export-method=app-store",
		"--export-options-plist=ios/ExportOptions.plist",
	}, args)
}

func TestBuildReleaseArgs_AdditionalParams(t *testing.T) {
	cfg := config{
		AdditionalParams: `--public-key-cmd="echo hi"`,
		PatchSigning:     true,
	}
	spec := platformSpec{displayName: "Android", platformArg: "android", additionalParams: "--split-per-abi"}

	args, err := buildReleaseArgs(cfg, spec, "")
	require.NoError(t, err)

	assert.Equal(t, []string{
		"--json", "release", "android",
		"--artifact=apk",
		"--public-key-cmd=echo hi",
		"--",
		"--split-per-abi",
	}, args)
}

func TestShorebirdRevision(t *testing.T) {
	root := t.TempDir()
	binPath := filepath.Join(root, "bin", "shorebird")
	require.NoError(t, os.MkdirAll(filepath.Dir(binPath), 0o755))
	require.NoError(t, os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0o755))

	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}
	git("init", "-q")
	git("add", ".")
	git("-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "init")
	want := git("rev-parse", "HEAD")

	rev, err := shorebirdRevision(binPath)
	require.NoError(t, err)
	assert.Equal(t, want[:len(want)-1], rev)
}

func TestBuildReleaseArgs_SigningGroupsAndNativeCache(t *testing.T) {
	cfg := config{
		AndroidOutputType: "apk",
		PatchGroups:       []string{"beta", "white label"},
		NativeCache:       true,
		PatchSigning:      false,
	}
	spec := platformSpec{displayName: "Android", platformArg: "android"}

	args, err := buildReleaseArgs(cfg, spec, "")
	require.NoError(t, err)

	assert.Equal(t, []string{
		"--json", "release", "android",
		"--patch-group=beta",
		"--patch-group=white label",
		"--no-patch-signing",
		"--native-cache",
		"--artifact=apk",
	}, args)
}

func TestBuildReleaseArgs_PublicKeyPath(t *testing.T) {
	cfg := config{PatchSigning: true, PublicKeyPath: "keys/public.pem", IOSCodesign: true}
	spec := platformSpec{displayName: "iOS", platformArg: "ios"}

	args, err := buildReleaseArgs(cfg, spec, "")
	require.NoError(t, err)

	assert.Equal(t, []string{"--json", "release", "ios", "--public-key-path=keys/public.pem"}, args)
}

func TestBuildReleaseArgs_BuildOnly(t *testing.T) {
	tests := []struct {
		name      string
		platform  string
		exportDir string
		want      []string
	}{
		{
			name:     "no export dir",
			platform: "android",
			want:     []string{"--json", "release", "android", "--no-upload", "--artifact=apk"},
		},
		{
			name:      "single platform exports to the dir itself",
			platform:  "android",
			exportDir: "/tmp/export",
			want:      []string{"--json", "release", "android", "--no-upload", "--export-dir=/tmp/export", "--artifact=apk"},
		},
		{
			name:      "both platforms export to per-platform subdirs",
			platform:  "both",
			exportDir: "/tmp/export",
			want:      []string{"--json", "release", "android", "--no-upload", "--export-dir=/tmp/export/android", "--artifact=apk"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config{
				Platform:     tt.platform,
				ReleaseMode:  releaseModeBuildOnly,
				ExportDir:    tt.exportDir,
				PatchSigning: true,
				// Patch groups are refused with --no-upload, so they must never be passed.
				PatchGroups: []string{"beta"},
			}
			spec := platformSpec{displayName: "Android", platformArg: "android"}

			args, err := buildReleaseArgs(cfg, spec, "")
			require.NoError(t, err)
			assert.Equal(t, tt.want, args)
		})
	}
}

func TestBuildUploadArgs(t *testing.T) {
	cfg := config{PatchGroups: []string{"beta"}, Flavor: "prod", DryRun: true}

	assert.Equal(t, []string{
		"--json", "release", "--upload-from=/tmp/export/release-android.json", "--patch-group=beta",
	}, buildUploadArgs(cfg, "/tmp/export/release-android.json"))
}

func TestValidateConfig(t *testing.T) {
	valid := config{ShorebirdToken: "sb_api_abc", PatchSigning: true, ReleaseMode: releaseModeBuildAndUpload}

	tests := []struct {
		name    string
		mutate  func(*config)
		wantErr string
	}{
		{name: "valid", mutate: func(*config) {}},
		{name: "empty token", mutate: func(c *config) { c.ShorebirdToken = "" }, wantErr: "empty"},
		{name: "legacy CI token", mutate: func(c *config) { c.ShorebirdToken = "eyJsZWdhY3k=" }, wantErr: "sb_api_"},
		{
			name:    "unsigned with public key",
			mutate:  func(c *config) { c.PatchSigning = false; c.PublicKeyPath = "public.pem" },
			wantErr: "public_key_path",
		},
		{
			name:    "export dir outside build_only",
			mutate:  func(c *config) { c.ExportDir = "export" },
			wantErr: "export_dir",
		},
		{
			name:    "build_only with dry run",
			mutate:  func(c *config) { c.ReleaseMode = releaseModeBuildOnly; c.DryRun = true },
			wantErr: "dry_run",
		},
		{
			name:    "build_only with patch groups",
			mutate:  func(c *config) { c.ReleaseMode = releaseModeBuildOnly; c.PatchGroups = []string{"beta"} },
			wantErr: "patch_group_list",
		},
		{
			name:    "upload_only without manifests",
			mutate:  func(c *config) { c.ReleaseMode = releaseModeUploadOnly },
			wantErr: "release_manifest_list",
		},
		{
			name: "upload_only with manifests and patch groups",
			mutate: func(c *config) {
				c.ReleaseMode = releaseModeUploadOnly
				c.ReleaseManifests = []string{"export"}
				c.PatchGroups = []string{"beta"}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.mutate(&cfg)
			err := validateConfig(cfg)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestShorebirdYamlFlutterVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "no pin", content: "app_id: abc\n"},
		{name: "full version", content: "app_id: abc\nflutter_version: 3.47.7\n", want: "3.47.7"},
		{name: "major.minor stays text, not a float", content: "app_id: abc\nflutter_version: 3.40\n", want: "3.40"},
		{name: "nested key is not a pin", content: "app_id: abc\nflavors:\n  flutter_version: 3.40\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "shorebird.yaml"), []byte(tt.content), 0o644))

			got, err := shorebirdYamlFlutterVersion(dir)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseReleaseEnvelope(t *testing.T) {
	t.Run("published release", func(t *testing.T) {
		stdout := `{"status":"success","data":{"app_id":"a","platforms":["android"],"releases":[{"id":123,"app_id":"a","version":"1.2.3+4","flutter_revision":"abc","flutter_version":"3.50.4","platform_statuses":{"android":"active"}}]},"meta":{"version":"1.6.161","command":"release"}}` + "\n"

		res, err := parseReleaseEnvelope(stdout, "/project", false)
		require.NoError(t, err)
		assert.Equal(t, releaseResult{releaseID: "123", releaseVersion: "1.2.3+4", flutterVersion: "3.50.4"}, res)
	})

	t.Run("dry run", func(t *testing.T) {
		stdout := `{"status":"success","data":{"dry_run":true,"app_id":"a","platform":"ios","release_version":"1.2.3+4","flutter_revision":"abc"},"meta":{}}`

		res, err := parseReleaseEnvelope(stdout, "/project", false)
		require.NoError(t, err)
		assert.Equal(t, releaseResult{releaseVersion: "1.2.3+4"}, res)
	})

	t.Run("build only, left in place", func(t *testing.T) {
		stdout := `{"status":"success","data":{"app_id":"a","platforms":["android"],"manifests":[{"platform":"android","release_type":"android","release_version":"1.2.3+4","path":"build/shorebird/release-android.json","files_to_sign":["build/app/outputs/bundle/release/app-release.aab"]}]},"meta":{}}`

		res, err := parseReleaseEnvelope(stdout, "/project", false)
		require.NoError(t, err)
		assert.Equal(t, releaseResult{
			releaseVersion: "1.2.3+4",
			manifests: []releaseManifest{{
				path:        "/project/build/shorebird/release-android.json",
				filesToSign: []string{"/project/build/app/outputs/bundle/release/app-release.aab"},
			}},
		}, res)
	})

	t.Run("build only, exported", func(t *testing.T) {
		stdout := `{"status":"success","data":{"app_id":"a","platforms":["android"],"manifests":[{"platform":"android","release_type":"android","release_version":"1.2.3+4","path":"/tmp/export/release-android.json","files_to_sign":["build/app/outputs/bundle/release/app-release.aab"]}]},"meta":{}}`

		res, err := parseReleaseEnvelope(stdout, "/project", true)
		require.NoError(t, err)
		assert.Equal(t, []string{"/tmp/export/build/app/outputs/bundle/release/app-release.aab"}, res.manifests[0].filesToSign)
	})

	t.Run("error envelope", func(t *testing.T) {
		_, err := parseReleaseEnvelope(`{"status":"error","error":{"message":"nope"}}`, "/project", false)
		assert.Error(t, err)
	})

	t.Run("not JSON", func(t *testing.T) {
		_, err := parseReleaseEnvelope("Release Version: 1.2.3", "/project", false)
		assert.Error(t, err)
	})
}
