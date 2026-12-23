package engine

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/magnuscloud/assets-gp-studio/engine/assess"
)

// The rule for GP-CR-01 (owner, 2026-12-23): a job that builds, tests or
// scans gets no cloud login, on any branch. Only a job that publishes or
// deploys does, and it never runs for pull requests.
//
// A GitHub Actions job that does both is split: the build job keeps its id
// (required checks and needs: still find it) and loses the login and what
// follows from it; a new <id>-publish job logs in and publishes exactly what
// the build job made, handed over as an artifact. Where a safe split cannot
// be read from the file, the stored keys stay and a note says why: a wrong
// guess would break the team's release.

const notPR = "github.event_name != 'pull_request' && github.event_name != 'pull_request_target'"

// jobSplit is one planned split, applied to the rendered file, so every
// other fix lands in both halves.
type jobSplit struct {
	job    *assess.Job
	id     string       // the new job
	moved  map[int]bool // step indexes that go to the new job
	images []string     // image references the build job hands over
	paths  []string     // files the build job hands over
	login  []string     // login step to add (keys were in the job's env:)
	onPR   bool
	// dependents wait for the new job as well
	dependents []string
}

var (
	buildRoles   = []string{"secrets", "sast", "sca", "iac", "image-scan", "image-build", "package-build", "sbom"}
	releaseRoles = []string{"push", "promote", "deploy", "sign", "attest"}

	buildWorkRE = regexp.MustCompile(`(?m)(^|[\s;&|(/])(npm|npx|pnpm|yarn|node|mvn|mvnw|gradle|gradlew|dotnet|go|cargo|pip|pip3|uv|poetry|python|python3|pytest|tox|make|jest)\s`)
	imageCmdRE  = regexp.MustCompile(`\bdocker\s+(buildx\s+|image\s+)?build\b|\bdocker\s+buildx\b|\bdocker\s+compose\b`)
	cloudCmdRE  = regexp.MustCompile(`(?m)(^|[\s;&|("'$])(aws|sam|cdk|terraform|tofu|serverless|eksctl|copilot|eb)\s|\.dkr\.ecr\.`)
	stepsRefRE  = regexp.MustCompile(`\bsteps\.([\w-]+)`)
	tagArgRE    = regexp.MustCompile(`(?:^|\s)(?:-t|--tag)(?:=|\s+)("[^"]+"|'[^']+'|(?:\$\{\{[^}]*\}\}|[^\s"'\\])+)`)
	exprRE      = regexp.MustCompile(`\$\{\{\s*([^}]*?)\s*\}\}`)
	shellVarRE  = regexp.MustCompile(`\$\{?([A-Za-z_]\w*)`)
	s3SourceRE  = regexp.MustCompile(`\baws\s+s3\s+(?:sync|cp|mv)\s+(\S+)\s+["']?s3://`)
	filebRE     = regexp.MustCompile(`\bfileb://([^\s"']+)`)
	localPathRE = regexp.MustCompile(`^[\w][\w./-]*$`)
	assignRE    = regexp.MustCompile(`^[A-Za-z_]\w*=`)
)

// save returns a function that undoes every edit made after the call.
func (f *editFile) save() func() {
	lines, fixes := append([]string(nil), f.lines...), append([]ModFix(nil), f.fixes...)
	a, b, d := map[int][]string{}, map[int][]string{}, map[int]bool{}
	for k, v := range f.insertA {
		a[k] = append([]string(nil), v...)
	}
	for k, v := range f.insertB {
		b[k] = append([]string(nil), v...)
	}
	for k, v := range f.deleted {
		d[k] = v
	}
	return func() { f.lines, f.fixes, f.insertA, f.insertB, f.deleted = lines, fixes, a, b, d }
}

// limit records that the job now runs only outside pull requests.
func (m *modernizer) limit(j *assess.Job) {
	if m.limited == nil {
		m.limited = map[*assess.Job]bool{}
	}
	m.limited[j] = true
}

// ghNotPR keeps a whole release job off pull requests.
func (m *modernizer) ghNotPR(f *editFile, j *assess.Job) bool {
	from, to := f.block(j.Pos.Line)
	in := indent(f.line(j.Pos.Line)) + 2
	n := f.key(from+1, to, in, "if")
	if n == 0 {
		if strings.TrimSpace(f.line(j.Pos.Line)) != j.ID+":" {
			return false
		}
		f.insertA[j.Pos.Line] = append(f.insertA[j.Pos.Line], spaces(in)+"if: "+notPR)
	} else {
		if _, e := f.block(n); e != n || strings.HasSuffix(strings.TrimSpace(f.line(n)), "|") {
			return false
		}
		old := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(j.If), "${{"), "}}"))
		f.lines[n-1] = spaces(in) + "if: (" + old + ") && " + notPR
	}
	f.fix("GP-CR-01", j.Pos.Line, "job %s: run only outside pull requests, because it can now log in to AWS", j.ID)
	return true
}

func (m *modernizer) inRepo(p string) bool {
	full, err := SafeJoin(m.dir, p)
	if err != nil {
		return false
	}
	_, err = os.Lstat(full)
	return err == nil
}

func hasAnyRole(s *assess.Step, roles []string) bool {
	for _, r := range roles {
		if s.HasRole(r) {
			return true
		}
	}
	return false
}

func isAWSLogin(s *assess.Step) bool {
	return strings.HasPrefix(strings.ToLower(s.Uses), "aws-actions/configure-aws-credentials@")
}

// buildStep: the step builds, tests or scans.
func buildStep(s *assess.Step) bool {
	return hasAnyRole(s, buildRoles) || imageCmdRE.MatchString(s.Run+"\n") || buildWorkRE.MatchString(s.Run+"\n")
}

// buildJob: some step of the job builds, tests or scans.
func buildJob(j *assess.Job) bool {
	for _, s := range j.AllSteps() {
		if buildStep(s) {
			return true
		}
	}
	return false
}

// planSplit decides how a mixed job splits; why says what prevents it.
func (m *modernizer) planSplit(j *assess.Job) (sp *jobSplit, why string) {
	f := m.file(j.Pos.File)
	if f == nil {
		return nil, "its file cannot be edited"
	}
	from, to := f.block(j.Pos.Line)
	in := indent(f.line(j.Pos.Line)) + 2
	if !strings.HasPrefix(strings.TrimSpace(f.line(j.Pos.Line)), j.ID+":") || strings.TrimSpace(f.line(j.Pos.Line)) != j.ID+":" {
		return nil, "its layout is not one GP Studio edits"
	}
	keys := f.jobKeys(from, to, in)
	for _, k := range keys {
		switch k.name {
		case "name", "runs-on", "env", "permissions", "concurrency", "defaults", "timeout-minutes", "needs", "if", "steps", "outputs":
		default:
			return nil, "it has " + k.name + ":"
		}
		if k.name == "permissions" && strings.TrimSpace(f.line(k.from)) != "permissions:" {
			return nil, "its permissions: are on one line"
		}
	}
	if strings.Contains(j.If, "always()") || strings.Contains(j.If, "failure()") || strings.Contains(j.If, "cancelled()") {
		return nil, "its if: runs it after failures"
	}
	items := f.stepItems(from, to, in)
	if len(items) != len(j.Steps) {
		return nil, "it runs local actions or has steps GP Studio cannot read one by one"
	}
	ids := make([]string, len(items))
	text := make([]string, len(items))
	for i, it := range items {
		if j.Steps[i].FromAction != "" || j.Steps[i].Pos.Line != it.from {
			return nil, "it runs local actions or has steps GP Studio cannot read one by one"
		}
		if n := f.key(it.from, it.to, f.keyIndent(it.from), "id"); n > 0 {
			_, v, _ := strings.Cut(f.line(n), "id:")
			ids[i] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
		text[i] = strings.Join(f.lines[it.from-1:it.to], "\n")
	}

	// What moves: the logins, and from the first of them (or the first step
	// that uses the cloud) every step that does not build, test or scan.
	sp = &jobSplit{job: j, id: j.ID + "-publish", moved: map[int]bool{}, onPR: m.o.RunsOnPR(j)}
	if j.Pipeline.Job(sp.id) != nil {
		return nil, "a job " + sp.id + " already exists"
	}
	started, installer, checkout := false, false, false
	for i, s := range j.Steps {
		uses, _, _ := strings.Cut(strings.ToLower(s.Uses), "@")
		login := isAWSLogin(s)
		cloud := cloudCmdRE.MatchString(s.Run + "\n")
		release := hasAnyRole(s, releaseRoles)
		started = started || login || cloud || release || strings.HasPrefix(uses, "aws-actions/")
		if uses == "actions/checkout" {
			checkout = true
			continue
		}
		if uses == "sigstore/cosign-installer" {
			installer = true
			sp.moved[i] = true
			continue
		}
		if !started {
			continue
		}
		if (login && s.With["role-chaining"] != "") || s.Uses != "" && s.If != "" && strings.Contains(s.If, "failure()") {
			return nil, "a step after the login runs on failures"
		}
		if buildStep(s) {
			// The registry's name in a tag needs no login; a command does.
			if release || cloudCmdRE.MatchString(strings.ReplaceAll(s.Run, ".dkr.ecr.", ".")+"\n") {
				return nil, "one step both builds and publishes or uses the cloud"
			}
			continue
		}
		switch {
		case uses == "actions/upload-artifact" || strings.HasPrefix(uses, "github/codeql-action/") || strings.HasPrefix(uses, "docker/setup-"):
			continue
		case s.Uses != "" && !strings.HasPrefix(uses, "aws-actions/") && uses != "docker/login-action" && uses != "azure/setup-kubectl" && uses != "azure/setup-helm":
			return nil, "GP Studio cannot tell which half " + s.Uses + " belongs to"
		}
		sp.moved[i] = true
	}
	movedIDs := map[string]bool{}
	for i := range items {
		if sp.moved[i] {
			movedIDs[ids[i]] = ids[i] != ""
		}
	}
	jobEnv := func(v string) bool {
		_, a := j.Env[v]
		_, b := j.Pipeline.Env[v]
		return a || b || strings.HasPrefix(v, "GITHUB_") || strings.HasPrefix(v, "RUNNER_")
	}
	needImages := false
	for i, s := range j.Steps {
		for _, r := range stepsRefRE.FindAllStringSubmatch(text[i], -1) {
			if movedIDs[r[1]] != sp.moved[i] {
				return nil, "its build and publish steps read each other's outputs (steps." + r[1] + ")"
			}
		}
		if !sp.moved[i] {
			if strings.Contains(s.Run, "GITHUB_ENV") || strings.Contains(s.Run, "GITHUB_PATH") {
				return nil, "a build step sets variables for later steps (GITHUB_ENV)"
			}
			continue
		}
		if s.Run == "" {
			continue
		}
		if strings.Contains(text[i], "working-directory:") || f.key(from+1, to, in, "defaults") > 0 {
			if s3SourceRE.MatchString(s.Run) || filebRE.MatchString(s.Run) {
				return nil, "it publishes files from a working-directory"
			}
		}
		if cmd := foreignCommand(s.Run, installer); cmd != "" {
			return nil, "its publish steps run " + cmd + ", which may need files or tools from the build"
		}
		if regexp.MustCompile(`\bdocker\s+(image\s+)?(push|tag|save)\b`).MatchString(s.Run) {
			needImages = true
		}
		for _, re := range []*regexp.Regexp{s3SourceRE, filebRE} {
			for _, mm := range re.FindAllStringSubmatch(s.Run, -1) {
				p := strings.TrimSuffix(strings.TrimPrefix(strings.Trim(mm[1], `"'`), "./"), "/")
				if strings.HasPrefix(p, "s3:") || strings.HasPrefix(p, "s3/") {
					continue
				}
				if !localPathRE.MatchString(p) || strings.Contains(p, "..") {
					return nil, "GP Studio cannot tell which files it publishes"
				}
				if !m.inRepo(p) { // not in the checkout: the build makes it
					sp.paths = append(sp.paths, p)
				}
			}
		}
	}
	sp.paths = dedupeStrings(sp.paths)
	if n := f.key(from+1, to, in, "outputs"); n > 0 {
		_, e := f.block(n)
		for _, r := range stepsRefRE.FindAllStringSubmatch(strings.Join(f.lines[n-1:e], "\n"), -1) {
			if movedIDs[r[1]] {
				return nil, "its outputs come from a publish step (steps." + r[1] + ")"
			}
		}
	}
	if needImages {
		for i, s := range j.Steps {
			if sp.moved[i] {
				continue
			}
			var tags []string
			uses, _, _ := strings.Cut(strings.ToLower(s.Uses), "@")
			run := strings.ReplaceAll(s.Run, "\\\n", " ")
			switch {
			case uses == "docker/build-push-action" || uses == "docker/bake-action":
				if s.With["load"] != "true" || s.With["push"] == "true" || strings.TrimSpace(s.With["tags"]) == "" {
					return nil, "GP Studio cannot tell which image its build hands over"
				}
				tags = strings.FieldsFunc(s.With["tags"], func(r rune) bool { return r == '\n' || r == ',' })
			case imageCmdRE.MatchString(run):
				if strings.Contains(run, "buildx") && !strings.Contains(run, "--load") {
					return nil, "its image build does not leave the image in the job"
				}
				for _, l := range strings.Split(run, "\n") {
					if imageCmdRE.MatchString(l) {
						for _, mm := range tagArgRE.FindAllStringSubmatch(l, -1) {
							tags = append(tags, mm[1])
						}
					}
				}
			}
			for _, t := range tags {
				t = strings.TrimSpace(t)
				plain := t
				for _, e := range exprRE.FindAllStringSubmatch(t, -1) {
					name, isEnv := strings.CutPrefix(e[1], "env.")
					if !strings.HasPrefix(e[1], "github.") && !(isEnv && jobEnv(name)) {
						return nil, "its image name is not known outside the build step"
					}
					plain = strings.Replace(plain, e[0], "x", 1)
				}
				if strings.Contains(plain, "$(") || strings.Contains(plain, "`") {
					return nil, "its image name is not known outside the build step"
				}
				for _, v := range shellVarRE.FindAllStringSubmatch(plain, -1) {
					if _, own := s.Env[v[1]]; own || !jobEnv(v[1]) {
						return nil, "its image name is not known outside the build step"
					}
				}
				sp.images = append(sp.images, t)
			}
		}
		if sp.images = dedupeStrings(sp.images); len(sp.images) == 0 {
			return nil, "GP Studio cannot tell which image its build hands over"
		}
	}
	if !checkout && len(sp.images)+len(sp.paths) == 0 {
		return nil, "GP Studio cannot tell what its build hands over"
	}
	for _, d := range j.Pipeline.Jobs {
		for _, n := range d.Needs {
			// A job that also runs for pull requests keeps waiting for the
			// build only, unless it is itself a release job.
			if n == j.ID && (!m.o.RunsOnPR(d) || !buildJob(d) && (d.HasRole("deploy") || d.HasRole("push") || d.HasRole("promote"))) {
				sp.dependents = append(sp.dependents, d.ID)
			}
		}
	}
	return sp, ""
}

// foreignCommand names the first command of a script that is not a plain
// publish or deploy command available on GitHub's runners.
func foreignCommand(run string, cosign bool) string {
	run = strings.ReplaceAll(run, "\\\n", " ")
	quoted := regexp.MustCompile(`"[^"]*"|'[^']*'`).ReplaceAllString(run, "Q")
	quoted = exprRE.ReplaceAllString(quoted, "E")
	for _, l := range regexp.MustCompile(`&&|\|\||[;|\n]`).Split(quoted, -1) {
		w := strings.Fields(l)
		for len(w) > 0 && assignRE.MatchString(w[0]) {
			w = w[1:]
		}
		if len(w) == 0 || strings.HasPrefix(w[0], "#") {
			continue
		}
		switch w[0] {
		case "aws":
			if len(w) > 1 && w[1] == "codeartifact" {
				return "aws codeartifact"
			}
		case "docker", "kubectl", "helm", "echo", "printf", "set", "export", "sleep", "jq", "sed", "cat", "curl", "mkdir", "test", "[", "exit":
		case "cosign":
			if !cosign {
				return "cosign"
			}
		default:
			return w[0]
		}
	}
	return ""
}

type span struct {
	name     string
	from, to int
}

// jobKeys lists the keys of the job mapping whose lines are [from+1, to].
func (f *editFile) jobKeys(from, to, in int) []span {
	var out []span
	for i := from + 1; i <= to; i++ {
		l := f.line(i)
		if blank(l) || indent(l) != in || strings.HasPrefix(strings.TrimSpace(l), "- ") {
			continue
		}
		name, _, ok := strings.Cut(strings.TrimSpace(l), ":")
		if !ok {
			continue
		}
		_, e := f.block(i)
		if e == i { // a list may sit at the key's own indentation
			for n := i + 1; n <= to && (blank(f.line(n)) || indent(f.line(n)) > in || strings.HasPrefix(strings.TrimSpace(f.line(n)), "- ")); n++ {
				if !blank(f.line(n)) {
					e = n
				}
			}
		}
		out = append(out, span{name, i, e})
	}
	return out
}

// stepItems lists the items of the job's steps:, each with the comments
// right above it left out.
func (f *editFile) stepItems(from, to, in int) []span {
	for _, k := range f.jobKeys(from, to, in) {
		if k.name != "steps" {
			continue
		}
		var out []span
		item := -1
		for i := k.from + 1; i <= k.to; i++ {
			l := f.line(i)
			if blank(l) {
				continue
			}
			if item < 0 {
				item = indent(l)
			}
			if indent(l) == item && strings.HasPrefix(strings.TrimSpace(l), "- ") {
				_, e := f.block(i)
				out = append(out, span{"", i, e})
			}
		}
		return out
	}
	return nil
}

// apply splits the job in the rendered file.
func (sp *jobSplit) apply(b []byte, tools Tools) ([]byte, error) {
	s := string(b)
	f := &editFile{nl: strings.HasSuffix(s, "\n"), insertA: map[int][]string{}, insertB: map[int][]string{}, deleted: map[int]bool{}}
	f.lines = strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	jobs := f.topKey("jobs")
	if jobs == 0 {
		return nil, fmt.Errorf("no jobs:")
	}
	_, end := f.block(jobs)
	jin := 0
	for i := jobs + 1; i <= end && jin == 0; i++ {
		if !blank(f.line(i)) {
			jin = indent(f.line(i))
		}
	}
	in := jin + 2
	at := f.key(jobs+1, end, jin, sp.job.ID)
	if at == 0 {
		return nil, fmt.Errorf("job %s not found", sp.job.ID)
	}
	from, to := f.block(at)
	items := f.stepItems(from, to, in)
	if len(items) != len(sp.job.Steps) {
		return nil, fmt.Errorf("job %s: steps changed", sp.job.ID)
	}
	action := func(key string) string {
		a := tools.Actions[key]
		return "uses: " + a.Repo + "@" + a.SHA + " # " + a.Tag
	}
	pad := func(n int, ls ...string) []string {
		for i := range ls {
			ls[i] = spaces(n) + ls[i]
		}
		return ls
	}
	del := func(k span) {
		for i := k.from; i <= k.to; i++ {
			f.deleted[i] = true
		}
	}
	item := indent(f.line(items[0].from))

	// The new job: the build job's own settings, then its publish steps.
	out := []string{"", spaces(jin) + "# Added by GP Studio Modernize: the only half of " + sp.job.ID + " that logs in to the cloud.", spaces(jin) + sp.id + ":"}
	needs := []string{sp.job.ID}
	cond := ""
	for _, k := range f.jobKeys(from, to, in) {
		lines := append([]string(nil), f.lines[k.from-1:k.to]...)
		switch k.name {
		case "needs":
			v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[0]), "needs:"))
			v, _, _ = strings.Cut(v, " #")
			for _, n := range strings.Split(strings.Trim(v, "[]"), ",") {
				needs = append(needs, strings.Trim(strings.TrimSpace(n), `"'`))
			}
			for _, l := range lines[1:] {
				if n, ok := strings.CutPrefix(strings.TrimSpace(l), "- "); ok {
					n, _, _ = strings.Cut(n, " #")
					needs = append(needs, strings.Trim(strings.TrimSpace(n), `"'`))
				}
			}
			// The code scan gates publishing, not the build.
			del(k)
			if len(sp.job.Needs) > 0 {
				f.insertA[k.from] = pad(in, "needs: ["+strings.Join(sp.job.Needs, ", ")+"]")
			}
		case "if":
			cond = sp.job.If
		case "name":
			l := strings.TrimRight(lines[0], " ")
			if q := l[len(l)-1:]; q == `"` || q == "'" {
				l = l[:len(l)-1] + " (publish)" + q
			} else {
				l += " (publish)"
			}
			out = append(out, l)
		case "permissions":
			out = append(out, lines...)
			for i := k.from; i <= k.to; i++ {
				if strings.HasPrefix(strings.TrimSpace(f.line(i)), "id-token:") {
					f.deleted[i] = true
				}
			}
			if !strings.Contains(strings.Join(lines, "\n"), "id-token: write") {
				return nil, fmt.Errorf("job %s: no id-token scope", sp.job.ID)
			}
		case "concurrency":
			out = append(out, lines...)
			del(k)
		case "outputs", "steps":
		default:
			out = append(out, lines...)
		}
	}
	var clean []string
	for _, n := range dedupeStrings(needs) {
		if n != "" {
			clean = append(clean, n)
		}
	}
	cond = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(cond), "${{"), "}}"))
	switch {
	case cond == "":
		cond = notPR
	case !assess.Restricted(cond):
		cond = "(" + cond + ") && " + notPR
	}
	head := append([]string(nil), out[:3]...)
	head = append(head, pad(in, "needs: ["+strings.Join(clean, ", ")+"]", "if: "+cond)...)
	out = append(head, out[3:]...)
	out = append(out, spaces(in)+"steps:")

	for i, s := range sp.job.Steps {
		if strings.HasPrefix(strings.ToLower(s.Uses), "actions/checkout@") {
			out = append(out, f.lines[items[i].from-1:items[i].to]...)
			break
		}
	}
	var hand []string
	handover := func(title, name, path, dest string) {
		hand = append(hand, pad(item, "- name: Hand over "+title)...)
		if sp.onPR {
			hand = append(hand, pad(item+2, "if: "+notPR)...)
		}
		hand = append(hand, pad(item+2, action("upload-artifact"), "with:", "  name: "+name, "  path: "+path, "  if-no-files-found: error", "  include-hidden-files: true", "  retention-days: 1")...)
		out = append(out, pad(item, "- name: Take over "+title)...)
		out = append(out, pad(item+2, action("download-artifact"), "with:", "  name: "+name, "  path: "+dest)...)
	}
	if len(sp.images) > 0 {
		hand = append(hand, pad(item, "- name: Save the image for "+sp.id)...)
		if sp.onPR {
			hand = append(hand, pad(item+2, "if: "+notPR)...)
		}
		hand = append(hand, pad(item+2, "run: |", `  docker save -o "$RUNNER_TEMP/gpstudio-image.tar" `+strings.Join(sp.images, " "))...)
		handover("the image", sp.job.ID+"-image", "${{ runner.temp }}/gpstudio-image.tar", "${{ runner.temp }}")
		out = append(out, pad(item, "- name: Load the image", "  run: |", `    docker load -i "$RUNNER_TEMP/gpstudio-image.tar"`)...)
	}
	for i, p := range sp.paths {
		dest := p
		if strings.Contains(p[strings.LastIndex(p, "/")+1:], ".") { // a file lands in its folder
			dest = "."
			if d := strings.LastIndex(p, "/"); d >= 0 {
				dest = p[:d]
			}
		}
		handover(p, fmt.Sprintf("%s-files-%d", sp.job.ID, i+1), p, dest)
	}
	for _, l := range sp.login {
		out = append(out, spaces(item)+l)
	}
	for i := range items {
		if !sp.moved[i] {
			continue
		}
		k := items[i]
		for k.from > 1 && strings.HasPrefix(strings.TrimSpace(f.line(k.from-1)), "#") && indent(f.line(k.from-1)) >= item {
			k.from--
		}
		out = append(out, f.lines[k.from-1:k.to]...)
		del(k)
	}
	f.insertA[to] = append(append(f.insertA[to], hand...), out...)

	for _, d := range sp.dependents {
		n := f.key(jobs+1, end, jin, d)
		if n == 0 {
			continue
		}
		df, dt := f.block(n)
		k := f.key(df+1, dt, in, "needs")
		if k == 0 {
			continue
		}
		l := strings.TrimRight(f.line(k), " ")
		v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "needs:"))
		v, _, _ = strings.Cut(v, " #")
		v = strings.TrimSpace(v)
		if v == "" {
			for i := k + 1; i <= dt; i++ {
				if strings.HasPrefix(strings.TrimSpace(f.line(i)), "- ") {
					f.insertB[i] = append(f.insertB[i], spaces(indent(f.line(i)))+"- "+sp.id)
					break
				}
			}
			continue
		}
		f.lines[k-1] = spaces(in) + "needs: [" + strings.Trim(v, "[]") + ", " + sp.id + "]"
	}
	return f.render(), nil
}
