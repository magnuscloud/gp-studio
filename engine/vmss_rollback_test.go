package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeAzure stands in for the pinned Azure CLI container of vmss-deploy.sh:
// a small model of a scale set. RESULT is how an upgrade to a new image ends;
// like the real CLI, the update waits for the upgrade and fails with it.
const fakeAzure = `#!/bin/sh
args="$*"
echo "$args" >> "$STATE/calls"
case "$args" in
*upgradePolicy.mode*) echo Rolling ;;
*"vmss show"*) cat "$STATE/image" ;;
*"vmss update"*)
  [ "$RESULT" != Denied ] || { echo "AuthorizationFailed" >&2; exit 1; }
  i=${args#*'{"id":"'}; echo "${i%%\"*}" > "$STATE/image"
  case "$(cat "$STATE/image")" in
  */1.0.1) echo Completed > "$STATE/code" ;;
  *) echo "$RESULT" > "$STATE/code"; [ "$RESULT" != Faulted ] || exit 1 ;;
  esac ;;
*get-latest*) cat "$STATE/code"; echo 2026-01-01T00:00:05.12+00:00 ;;
*list-instances*) ;;
esac
`

// A failed rolling upgrade puts the previous image back and fails the job.
func TestVmssDeployRollsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script runs on Linux runners")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh is not installed")
	}
	script, err := filepath.Abs("../testdata/cases/jk-go-vmss/golden/files/.gpstudio/deploy/vmss-deploy.sh")
	if err != nil {
		t.Fatal(err)
	}
	image := func(version string) string {
		return "/subscriptions/s/resourceGroups/g/providers/Microsoft.Compute/galleries/gal/images/app/versions/" + version
	}
	for _, c := range []struct {
		name, before, result, want, after string
		fails                             bool
	}{
		{"completed", image("1.0.1"), "Completed", "Deployed " + image("1.0.2") + " to web.", "1.0.2", false},
		{"already there", image("1.0.2"), "Completed", "already runs", "1.0.2", false},
		{"faulted", image("1.0.1"), "Faulted", "web is back on " + image("1.0.1") + ". The new release is not deployed.", "1.0.1", true},
		{"cancelled", image("1.0.1"), "Cancelled", "web is back on " + image("1.0.1"), "1.0.1", true},
		{"no gallery image before", "", "Faulted", "put it back by hand", "1.0.2", true},
		{"never finishes", image("1.0.1"), "RollingForward", "not finished after 120 minutes", "1.0.2", true},
		{"not allowed", image("1.0.1"), "Denied", "web was not changed", "1.0.1", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, text string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write("docker", fakeAzure)
			write("image", c.before+"\n")
			// The clock moves only when the script sleeps.
			write("clock", "1000")
			write("sleep", "#!/bin/sh\necho $(($(cat \"$STATE/clock\") + $1)) > \"$STATE/clock\"\n")
			write("date", "#!/bin/sh\ncase \"$*\" in +%s) cat \"$STATE/clock\" ;; *) echo 2026-01-01T00:00:00 ;; esac\n")
			cmd := exec.Command("sh", script, image("1.0.2"))
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "STATE="+dir, "RESULT="+c.result,
				"AZURE_FEDERATED_TOKEN_FILE="+filepath.Join(dir, "token"),
				"GPSTUDIO_VMSS=/subscriptions/s/resourceGroups/g/providers/Microsoft.Compute/virtualMachineScaleSets/web")
			out, err := cmd.CombinedOutput()
			if (err != nil) != c.fails || !strings.Contains(string(out), c.want) {
				t.Fatalf("error %v, want failure %v and %q in:\n%s", err, c.fails, c.want, out)
			}
			now, err := os.ReadFile(filepath.Join(dir, "image"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(strings.TrimSpace(string(now)), "/"+c.after) {
				t.Errorf("the scale set ends on %q, want %s", now, c.after)
			}
			if left, _ := filepath.Glob(filepath.Join(dir, ".gpstudio-deploy.*")); len(left) != 0 {
				t.Errorf("the sign-in folder is left behind: %v", left)
			}
		})
	}
}
