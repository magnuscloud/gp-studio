package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeDocker stands in for the pinned containers of mig-deploy.sh: jq runs
// the machine's jq, and gcloud and the API answer from a small model of a
// managed instance group. HEALTH is the health of the new template's
// instance; LOGIN_EXPIRES makes every sign-in after the first one fail.
const fakeDocker = `#!/bin/sh
args="$*"
echo "$args" >> "$STATE/calls"
case "$args" in
*jqlang/jq*)
  while [ "$1" != "${1#*jqlang/jq}" ] || [ "${1#*jqlang}" = "$1" ]; do
    last="$1"; shift
    case "$last" in *jqlang/jq*) break ;; esac
  done
  exec jq "$@" ;;
*print-access-token*)
  if [ -n "$LOGIN_EXPIRES" ] && [ -e "$STATE/signed-in" ]; then exit 1; fi
  : > "$STATE/signed-in"; echo token; exit 0 ;;
*instanceTemplates/web-1)
  echo '{"properties":{"disks":[{"boot":true,"initializeParams":{"sourceImage":"old"}}]}}'; exit 0 ;;
*"curl -sSf"*) echo '{}'; exit 0 ;;
esac
template=web-1
[ ! -e "$STATE/template" ] || template=$(cat "$STATE/template")
url=https://www.googleapis.com/compute/v1/projects/p-123456/global/instanceTemplates
case "$args" in
*start-update*)
  t=${args##*template=}; t=${t%% *}; echo "${t##*/}" > "$STATE/template" ;;
*wait-until*) ;;
*list-instances*)
  health=HEALTHY; [ "$template" = web-1 ] || health="$HEALTH"
  echo '[{"instance":"zones/z/instances/web-a","instanceStatus":"RUNNING","currentAction":"VERIFYING","version":{"instanceTemplate":"'"$url/$template"'"},"instanceHealth":[{"detailedHealthState":"'"$health"'"}]}]' ;;
*describe*)
  stable=true; [ "$template" = web-1 ] || [ "$HEALTH" = HEALTHY ] || stable=false
  echo '{"versions":[{"instanceTemplate":"'"$url/$template"'"}],"autoHealingPolicies":[{"initialDelaySec":180}],"status":{"isStable":'$stable',"versionTarget":{"isReached":true}}}' ;;
esac
`

// The deploy script notices an instance that stays unhealthy, and an update
// that outlives its sign-in, and goes back to the previous template.
func TestMigDeployRollsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script runs on Linux runners")
	}
	for _, tool := range []string{"sh", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	script, err := filepath.Abs("../testdata/cases/jk-go-mig/golden/files/.gpstudio/deploy/mig-deploy.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, health, expires, want string
		fails                       bool
	}{
		{"healthy", "HEALTHY", "", "Deployed projects/p-123456/global/images/app-1 to web.", false},
		{"unhealthy", "UNHEALTHY", "", "web-a did not become healthy in 300 seconds. Rolling back to web-1", true},
		{"starting forever", "UNKNOWN", "", "the update did not finish in two hours. Rolling back to web-1", true},
		{"sign-in expires", "UNKNOWN", "yes", "runs out before the update has finished. Rolling back to web-1", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, text string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write("docker", fakeDocker)
			// The clock moves only when the script sleeps.
			write("clock", "1000")
			write("sleep", "#!/bin/sh\necho $(($(cat \"$STATE/clock\") + $1)) > \"$STATE/clock\"\n")
			write("date", "#!/bin/sh\ncase \"$*\" in +%s) cat \"$STATE/clock\" ;; *) echo 20260101-000000 ;; esac\n")
			cmd := exec.Command("sh", script, "projects/p-123456/global/images/app-1")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "STATE="+dir,
				"HEALTH="+c.health, "LOGIN_EXPIRES="+c.expires, "GPSTUDIO_GCP_DIR="+dir,
				"GPSTUDIO_MIG=projects/p-123456/zones/us-central1-a/instanceGroupManagers/web")
			out, err := cmd.CombinedOutput()
			if (err != nil) != c.fails || !strings.Contains(string(out), c.want) {
				t.Fatalf("error %v, want failure %v and %q in:\n%s", err, c.fails, c.want, out)
			}
			now, err := os.ReadFile(filepath.Join(dir, "template"))
			if err != nil {
				t.Fatal(err)
			}
			if back := strings.TrimSpace(string(now)) == "web-1"; back != c.fails {
				t.Errorf("the group ends on %s", now)
			}
			if left, _ := filepath.Glob(filepath.Join(dir, ".gpstudio-deploy.*")); len(left) != 0 {
				t.Errorf("the token's folder is left behind: %v", left)
			}
		})
	}
}
