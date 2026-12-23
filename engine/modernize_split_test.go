package engine_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/magnuscloud/assets-gp-studio/engine"
	"github.com/magnuscloud/assets-gp-studio/engine/assess"
)

// The rule (owner, 2026-12-23): jobs that build, test or scan get no cloud
// login, on any branch; only jobs that publish or deploy do, and those
// never run for pull requests.

var noLoginRoles = []string{"secrets", "sast", "sca", "iac", "image-scan", "image-build", "package-build"}

// It returns how many jobs log in.
func checkNoLoginInBuildJobs(t *testing.T, name string, o *assess.Observed) (logins int) {
	t.Helper()
	for _, p := range o.Pipelines {
		for _, j := range p.Jobs {
			perms := j.Permissions
			if perms == nil {
				perms = p.Permissions
			}
			login := perms != nil && (perms.All == "write-all" || perms.Scopes["id-token"] == "write")
			_, tok := j.Env["AWS_WEB_IDENTITY_TOKEN_FILE"]
			login = login || tok
			for _, s := range j.Steps {
				for _, k := range []string{"awsCredentials", "azureSubscription", "connectedServiceNameARM", "role-to-assume"} {
					login = login || s.With[k] != ""
				}
				login = login || strings.Contains(s.Run, "withCredentials(") && strings.Contains(s.Run, "ID_TOKEN")
			}
			if !login {
				continue
			}
			logins++
			if o.RunsOnPR(j) {
				t.Errorf("%s: job %s can log in to the cloud and runs for pull requests", name, j.ID)
			}
			for _, r := range noLoginRoles {
				if j.HasRole(r) {
					t.Errorf("%s: job %s can log in to the cloud and does %s", name, j.ID, r)
				}
			}
		}
	}
	return logins
}

// TestGeneratedBuildJobsHaveNoCloudLogin reads every generated pipeline
// back (all four CI systems and clouds; Migrate generates with the same
// engine) and checks the rule on the files themselves and on the model.
func TestGeneratedBuildJobsHaveNoCloudLogin(t *testing.T) {
	tl := loadModTools(t)
	cases, _ := os.ReadDir(casesDir)
	seen := map[string]int{} // CI system prefix -> jobs that log in
	for _, cs := range cases {
		o, err := assess.Assess(filepath.Join(casesDir, cs.Name(), "golden", "files"), tl.ac, tl.ts, assess.Options{})
		if err != nil {
			t.Fatal(err)
		}
		ci, _, _ := strings.Cut(cs.Name(), "-")
		seen[ci] += checkNoLoginInBuildJobs(t, cs.Name(), o.Observed)
		cfg, _ := os.ReadFile(filepath.Join(casesDir, cs.Name(), "config.yaml"))
		for _, j := range generate(t, string(cfg)).Pipeline.AllJobs() {
			for _, s := range j.Steps {
				switch s.Tool {
				case "gitleaks", "semgrep", "trivy", "checkov", "syft", "hadolint":
					if j.Identity != "" {
						t.Errorf("%s: job %s runs %s with cloud identity %s", cs.Name(), j.ID, s.Tool, j.Identity)
					}
				}
				if s.Kind == engine.StepSetupRuntime && j.Identity != "" {
					t.Errorf("%s: job %s builds with cloud identity %s", cs.Name(), j.ID, j.Identity)
				}
			}
		}
	}
	for _, ci := range []string{"gha", "gl", "az", "jk"} {
		if seen[ci] == 0 {
			t.Errorf("no cloud login seen in the %s pipelines: the check reads nothing", ci)
		}
	}
	t.Logf("jobs that log in: %v", seen)
}

func modernizeRepo(t *testing.T, tl modTools, dir string, only ...string) (*engine.ChangeSet, *assess.Report) {
	t.Helper()
	r, err := assess.Assess(dir, tl.ac, tl.ts, assess.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cs, err := tl.cat.Modernize(dir, r, only)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ApplyChangeSet(dir, cs); err != nil {
		t.Fatal(err)
	}
	after, err := assess.Assess(dir, tl.ac, tl.ts, assess.Options{})
	if err != nil {
		t.Fatal(err)
	}
	checkNoLoginInBuildJobs(t, t.Name(), after.Observed)
	return cs, after
}

const ghHead = "on:\n  push:\n    branches: [main]\n  pull_request:\npermissions:\n  contents: read\njobs:\n"

const ghLogin = `      - uses: aws-actions/configure-aws-credentials@v4
        with:
          aws-access-key-id: ${{ secrets.AWS_ACCESS_KEY_ID }}
          aws-secret-access-key: ${{ secrets.AWS_SECRET_ACCESS_KEY }}
          aws-region: eu-west-1
`

func TestModernizeSplitsMixedJobs(t *testing.T) {
	tl := loadModTools(t)
	for _, tc := range []struct {
		name, jobs string
		want       []string // in the file afterwards
		not        []string
		needs      map[string]string // job -> needs, comma separated
	}{
		{"image", `  build:
    name: "Build"
    runs-on: ubuntu-24.04
    env:
      IMAGE: 111111111111.dkr.ecr.eu-west-1.amazonaws.com/app
    steps:
      - uses: actions/checkout@v4
      - run: npm ci && npm test
      - run: docker build -t "$IMAGE:${{ github.sha }}" .
` + ghLogin + `      # Log Docker in, then push.
      - id: ecr
        uses: aws-actions/amazon-ecr-login@v2
      - run: |
          docker push "$IMAGE:${{ github.sha }}"
          echo "pushed to ${{ steps.ecr.outputs.registry }}"
  test:
    needs: build
    runs-on: ubuntu-24.04
    steps:
      - run: npm run lint
  deploy:
    needs:
      - build
    if: github.ref == 'refs/heads/main'
    runs-on: ubuntu-24.04
    steps:
` + ghLogin + `      - run: aws ecs update-service --cluster c --service s --force-new-deployment
`,
			[]string{`docker save -o "$RUNNER_TEMP/gpstudio-image.tar" "$IMAGE:${{ github.sha }}"`, `name: "Build (publish)"`, "docker load -i"},
			[]string{"secrets.AWS_"},
			map[string]string{"build": "", "build-publish": "build", "test": "build", "deploy": "build-publish,build"}},
		{"files and job env keys", `  site:
    runs-on: ubuntu-24.04
    env:
      AWS_REGION: eu-west-1
      AWS_ACCESS_KEY_ID: ${{ secrets.AWS_ACCESS_KEY_ID }}
      AWS_SECRET_ACCESS_KEY: ${{ secrets.AWS_SECRET_ACCESS_KEY }}
    steps:
      - uses: actions/checkout@v4
      - run: npm ci && npm run build
      - run: aws s3 sync ./dist/ s3://example-site --delete
`,
			[]string{"path: dist", "Log in to AWS (OIDC, no stored keys)"}, []string{"secrets.AWS_"},
			map[string]string{"site": "", "site-publish": "site"}},
		{"deploy only", `  deploy:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v4
` + ghLogin + `      - run: aws ecs update-service --cluster c --service s --force-new-deployment
`,
			[]string{"if: github.event_name != 'pull_request'", "id-token: write"}, []string{"deploy-publish", "secrets.AWS_"},
			map[string]string{"deploy": ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeRepo(t, map[string]string{"package.json": `{"name":"x","version":"1.0.0"}`, "Dockerfile": "FROM scratch\n", ".github/workflows/ci.yml": ghHead + tc.jobs})
			for _, only := range [][]string{{"GP-CR-01"}, nil} { // alone, and then with every other fix
				d := copyTree(t, dir)
				_, after := modernizeRepo(t, tl, d, only...)
				if got := results(after)["GP-CR-01"]; rank[got] < rank[assess.Unknown] {
					t.Errorf("only %v: GP-CR-01 is %s", only, got)
				}
				p := filepath.Join(d, ".github", "workflows", "ci.yml")
				b, _ := os.ReadFile(p)
				for _, w := range tc.want {
					if !strings.Contains(string(b), w) {
						t.Errorf("only %v: lacks %q\n%s", only, w, b)
					}
				}
				for _, w := range tc.not {
					if strings.Contains(string(b), w) {
						t.Errorf("only %v: still has %q\n%s", only, w, b)
					}
				}
				for _, j := range after.Observed.Pipelines[0].Jobs {
					var n []string
					for _, x := range j.Needs {
						if x != "gpstudio-code-scan" {
							n = append(n, x)
						}
					}
					if want, ok := tc.needs[j.ID]; ok && strings.Join(n, ",") != want {
						t.Errorf("only %v: job %s needs %v, want %s", only, j.ID, n, want)
					}
				}
				if bin, err := exec.LookPath("actionlint"); err == nil {
					if out, err := exec.Command(bin, "-shellcheck=", p).CombinedOutput(); err != nil {
						t.Errorf("only %v: actionlint: %s\n%s", only, out, b)
					}
				}
			}
		})
	}
}

// Where a split cannot be read safely from the file, the job is left alone
// (keys included) and a note says why.
func TestModernizeLeavesUnclearMixedJobs(t *testing.T) {
	tl := loadModTools(t)
	job := func(keys, steps string) map[string]string {
		return map[string]string{"Dockerfile": "FROM scratch\n", ".github/workflows/ci.yml": ghHead + "  build:\n    runs-on: ubuntu-24.04\n" + keys + "    steps:\n      - uses: actions/checkout@v4\n" + steps}
	}
	for name, tc := range map[string]struct {
		files map[string]string
		why   string
	}{
		"build and push in one step": {job("", ghLogin+"      - run: docker build -t app . && docker push app\n"), "one step both builds and publishes"},
		"image named by the login": {job("", ghLogin+"      - id: ecr\n        uses: aws-actions/amazon-ecr-login@v2\n      - run: docker build -t ${{ steps.ecr.outputs.registry }}/app .\n      - run: docker push ${{ steps.ecr.outputs.registry }}/app\n"),
			"steps.ecr"},
		"matrix":              {job("    strategy:\n      matrix:\n        v: [1, 2]\n", "      - run: npm test\n"+ghLogin+"      - run: aws s3 ls\n"), "strategy:"},
		"team script":         {job("", "      - run: npm test\n"+ghLogin+"      - run: ./deploy.sh\n"), "./deploy.sh"},
		"variables via env":   {job("", "      - run: npm test && echo TAG=1 >> $GITHUB_ENV\n"+ghLogin+"      - run: aws s3 ls\n"), "GITHUB_ENV"},
		"unknown image name":  {job("", "      - run: |\n          TAG=$(git rev-parse HEAD)\n          docker build -t app:$TAG .\n"+ghLogin+"      - run: docker push app\n"), "image name"},
		"gitlab":              {map[string]string{".gitlab-ci.yml": "package:\n  script:\n    - npm ci && npm test\n    - aws configure set aws_secret_access_key \"$KEY\"\n    - aws s3 ls\n"}, "builds, tests or scans"},
		"jenkins mixed stage": {map[string]string{"Jenkinsfile": "pipeline {\n  agent any\n  environment {\n    AWS_ACCESS_KEY_ID = credentials('a')\n    AWS_SECRET_ACCESS_KEY = credentials('b')\n  }\n  stages {\n    stage('All') {\n      steps {\n        sh 'mvn -B verify'\n        sh 'aws s3 cp target/a.jar s3://b/'\n      }\n    }\n  }\n}\n"}, "stage All builds, tests or scans"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := writeRepo(t, tc.files)
			cs, _ := modernizeRepo(t, tl, dir, "GP-CR-01")
			if notes := strings.Join(cs.Notes, "\n"); len(cs.Files) != 0 || !strings.Contains(notes, tc.why) {
				t.Errorf("notes %s\ndiff:\n%s", notes, diffs(cs))
			}
			if len(cs.Skipped) != 1 {
				t.Errorf("skipped %v", cs.Skipped)
			}
		})
	}
}
