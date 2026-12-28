// nxtools
// Unit tests for `assets cleanup`: the pure latest-version selection logic, and the full
// CleanupAssets flow driven against an in-process fake Nexus server (httptest).

package assets

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"nxtools/env"
	"nxtools/repositories"
	"nxtools/shared"
	"nxtools/tasks"
)

// ---- helpers ---------------------------------------------------------------

// comp builds a component whose assets get their path as ID, so tests can assert on paths.
func comp(name, version string, paths ...string) ComponentSummary {
	c := ComponentSummary{Name: name, Version: version, Format: "test"}
	for _, p := range paths {
		c.Assets = append(c.Assets, shared.AssetSummary{ID: p, Path: p})
	}
	return c
}

func targetPaths(targets []cleanupTarget) []string {
	out := make([]string, 0, len(targets))
	for _, t := range targets {
		out = append(out, t.Asset.Path)
	}
	sort.Strings(out)
	return out
}

// ---- pure logic ------------------------------------------------------------

func TestFilenameArchitecture(t *testing.T) {
	cases := map[string]string{
		"nxtools-1.7.0-1.x86_64.rpm":     "x86_64",
		"nxtools-1.7.0-1.el9.noarch.rpm": "noarch",
		"nxtools-1.7.0-1.src.rpm":        "src",
		"nxtools_1.7.0-1_amd64.deb":      "amd64",
		"NXTOOLS_1.7.0-1_ARM64.DEB":      "arm64",
		"nxtools-udeb_1.0_all.udeb":      "all",
		"nxtools-1.7.0-r0.apk":           "",
		"chart-1.0.0.tgz":                "",
		"noarchinfo.rpm":                 "",
		"":                               "",
	}
	for in, want := range cases {
		if got := filenameArchitecture(in); got != want {
			t.Errorf("filenameArchitecture(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAssetVariant(t *testing.T) {
	cases := []struct {
		path, version, want string
	}{
		{"pool/n/nxtools/nxtools_1.7.0-1_amd64.deb", "1.7.0-1", "pool/n/nxtools|amd64"},
		{"/edge/main/x86_64/nxtools-1.7.0-r0.apk", "1.7.0-r0", "edge/main/x86_64|"},
		{"packages/aarch64/nxtools-1.7.0-1.aarch64.rpm", "1.7.0-1", "packages/aarch64|aarch64"},
		{"com/example/foo/1.1/foo-1.1.jar", "1.1", "com/example/foo|"},
		{"nxtools-1.0.0.tgz", "1.0.0", "|"},
	}
	for _, c := range cases {
		if got := assetVariant(shared.AssetSummary{Path: c.path}, c.version); got != c.want {
			t.Errorf("assetVariant(%q, %q) = %q, want %q", c.path, c.version, got, c.want)
		}
	}
}

func TestUniquePackageNames(t *testing.T) {
	got := uniquePackageNames([]string{" nxtools ", "", "stubber", "NXTools", "   ", "stubber"})
	want := []string{"nxtools", "stubber"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("uniquePackageNames = %v, want %v", got, want)
	}
	if got := uniquePackageNames([]string{"", "  "}); len(got) != 0 {
		t.Fatalf("blank names should all be dropped, got %v", got)
	}
}

func TestSelectCleanupTargets(t *testing.T) {
	cases := []struct {
		name       string
		format     string
		components []ComponentSummary // sorted latest first, as the search API returns them
		wantDelete []string
		wantKept   int
	}{
		{
			name:   "single package keeps only the latest version",
			format: "yum",
			components: []ComponentSummary{
				comp("nx", "1.7.0-1", "nx-1.7.0-1.x86_64.rpm"),
				comp("nx", "1.6.0-1", "nx-1.6.0-1.x86_64.rpm"),
				comp("nx", "1.5.0-1", "nx-1.5.0-1.x86_64.rpm"),
			},
			wantDelete: []string{"nx-1.5.0-1.x86_64.rpm", "nx-1.6.0-1.x86_64.rpm"},
			wantKept:   1,
		},
		{
			name:   "lagging architecture keeps its own latest build",
			format: "apt",
			components: []ComponentSummary{
				comp("nx", "1.7.0-1", "pool/n/nx/nx_1.7.0-1_amd64.deb"),
				comp("nx", "1.6.0-1", "pool/n/nx/nx_1.6.0-1_amd64.deb"),
				comp("nx", "1.6.0-1", "pool/n/nx/nx_1.6.0-1_arm64.deb"),
				comp("nx", "1.5.0-1", "pool/n/nx/nx_1.5.0-1_arm64.deb"),
			},
			wantDelete: []string{"pool/n/nx/nx_1.5.0-1_arm64.deb", "pool/n/nx/nx_1.6.0-1_amd64.deb"},
			wantKept:   2,
		},
		{
			name:   "alpine branches are cleaned up independently",
			format: "alpine",
			components: []ComponentSummary{
				comp("nx", "1.2-r0", "edge/main/x86_64/nx-1.2-r0.apk"),
				comp("nx", "1.1-r0", "v3.20/main/x86_64/nx-1.1-r0.apk"),
				comp("nx", "1.0-r0", "v3.20/main/x86_64/nx-1.0-r0.apk"),
			},
			wantDelete: []string{"v3.20/main/x86_64/nx-1.0-r0.apk"},
			wantKept:   2,
		},
		{
			name:   "latest version split across several components is kept whole",
			format: "yum",
			components: []ComponentSummary{
				comp("nx", "1.7.0-1", "nx-1.7.0-1.x86_64.rpm"),
				comp("nx", "1.7.0-1", "nx-1.7.0-1.el9.x86_64.rpm"),
				comp("nx", "1.6.0-1", "nx-1.6.0-1.x86_64.rpm"),
			},
			wantDelete: []string{"nx-1.6.0-1.x86_64.rpm"},
			wantKept:   2,
		},
		{
			name:   "an older multi-arch component only loses the arches that have a newer build",
			format: "apt",
			components: []ComponentSummary{
				comp("nx", "1.7.0-1", "pool/n/nx/nx_1.7.0-1_amd64.deb"),
				comp("nx", "1.6.0-1", "pool/n/nx/nx_1.6.0-1_amd64.deb", "pool/n/nx/nx_1.6.0-1_arm64.deb",
					"pool/n/nx/nx_1.6.0-1_arm64.deb.asc"),
			},
			wantDelete: []string{"pool/n/nx/nx_1.6.0-1_amd64.deb"},
			wantKept:   2,
		},
		{
			name:   "non-package assets go along with a fully stale component, components without package assets are ignored",
			format: "apt",
			components: []ComponentSummary{
				comp("nx", "1.7.0-1", "pool/n/nx/nx_1.7.0-1_amd64.deb", "pool/n/nx/nx_1.7.0-1_amd64.deb.asc"),
				comp("nx", "1.6.0-1", "pool/n/nx/nx_1.6.0-1_amd64.deb", "pool/n/nx/nx_1.6.0-1_amd64.deb.asc"),
				comp("nx", "1.5.0-1", "pool/n/nx/nx_1.5.0-1_amd64.deb.asc"),
			},
			wantDelete: []string{"pool/n/nx/nx_1.6.0-1_amd64.deb", "pool/n/nx/nx_1.6.0-1_amd64.deb.asc"},
			wantKept:   1,
		},
		{
			name:   "interleaved packages are resolved per package",
			format: "yum",
			components: []ComponentSummary{
				comp("nx", "2.0.0-1", "nx-2.0.0-1.x86_64.rpm"),
				comp("stubber", "1.9.0-1", "stubber-1.9.0-1.x86_64.rpm"),
				comp("nx", "1.0.0-1", "nx-1.0.0-1.x86_64.rpm"),
				comp("stubber", "1.8.0-1", "stubber-1.8.0-1.x86_64.rpm"),
				comp("lonely", "0.1.0-1", "lonely-0.1.0-1.x86_64.rpm"),
			},
			wantDelete: []string{"nx-1.0.0-1.x86_64.rpm", "stubber-1.8.0-1.x86_64.rpm"},
			wantKept:   3,
		},
		{
			name:   "maven: the version directory does not split a package into slots",
			format: "maven2",
			components: []ComponentSummary{
				comp("foo", "1.1", "com/example/foo/1.1/foo-1.1.jar", "com/example/foo/1.1/foo-1.1.pom"),
				comp("foo", "1.0", "com/example/foo/1.0/foo-1.0.jar", "com/example/foo/1.0/foo-1.0.pom"),
			},
			wantDelete: []string{"com/example/foo/1.0/foo-1.0.jar", "com/example/foo/1.0/foo-1.0.pom"},
			wantKept:   2,
		},
		{
			name:       "nothing to do",
			format:     "yum",
			components: []ComponentSummary{comp("nx", "1.7.0-1", "nx-1.7.0-1.x86_64.rpm")},
			wantDelete: []string{},
			wantKept:   1,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			targets, kept := selectCleanupTargets(c.format, c.components)
			if got := targetPaths(targets); !reflect.DeepEqual(got, c.wantDelete) {
				t.Errorf("deleted %v, want %v", got, c.wantDelete)
			}
			if kept != c.wantKept {
				t.Errorf("kept %d, want %d", kept, c.wantKept)
			}
		})
	}
}

func TestSelectCleanupTargets_ReportsVersion(t *testing.T) {
	targets, _ := selectCleanupTargets("yum", []ComponentSummary{
		comp("nx", "1.7.0-1", "nx-1.7.0-1.x86_64.rpm"),
		comp("nx", "1.6.0-1", "nx-1.6.0-1.x86_64.rpm"),
	})
	if len(targets) != 1 || targets[0].Version != "1.6.0-1" {
		t.Fatalf("targets = %+v, want a single 1.6.0-1 target", targets)
	}
}

// ---- fake Nexus ------------------------------------------------------------

type cleanupFakeNexus struct {
	mu         sync.Mutex
	repos      map[string]repositories.RepositorySummary
	components map[string][]ComponentSummary // per repo, sorted latest first
	tasks      []tasks.TaskSummary
	failDelete map[string]bool // asset IDs whose DELETE answers 500
	deleted    []string
	taskRuns   int
	pageSize   int
}

func newCleanupFixture(t *testing.T) *cleanupFakeNexus {
	t.Helper()

	origQuiet, origDryRun, origEnvfile := shared.QuietOutput, CleanupDryRun, shared.Envfile
	t.Cleanup(func() {
		shared.QuietOutput, CleanupDryRun, shared.Envfile = origQuiet, origDryRun, origEnvfile
	})
	shared.QuietOutput = true
	CleanupDryRun = false

	fn := &cleanupFakeNexus{
		repos:      map[string]repositories.RepositorySummary{},
		components: map[string][]ComponentSummary{},
		failDelete: map[string]bool{},
		pageSize:   2, // small on purpose, so every test also exercises pagination
	}
	srv := httptest.NewServer(http.HandlerFunc(fn.handle))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".config", "JFG", "nxtools")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	b, _ := json.Marshal(env.EnvironmentStruct{NexusServerUrl: srv.URL, Username: "admin", Password: "admin123"})
	if err := os.WriteFile(filepath.Join(cfgDir, "defaultEnv.json"), b, 0600); err != nil {
		t.Fatalf("write env config: %v", err)
	}
	shared.Envfile = "defaultEnv.json"

	return fn
}

// addRepo registers a repository, its components (latest first) and, for yum/apt, its reindex task.
func (fn *cleanupFakeNexus) addRepo(name, format, repoType string, components ...ComponentSummary) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.repos[name] = repositories.RepositorySummary{Name: name, Format: format, Type: repoType}
	for i := range components {
		components[i].Repository = name
		components[i].Format = format
	}
	fn.components[name] = components
	if format == "yum" || format == "apt" {
		fn.tasks = append(fn.tasks, tasks.TaskSummary{
			ID: "task-" + name, Name: "_reindex_" + name, Type: "repository." + format + ".rebuild.metadata",
		})
	}
}

func (fn *cleanupFakeNexus) handle(w http.ResponseWriter, r *http.Request) {
	fn.mu.Lock()
	defer fn.mu.Unlock()

	path := r.URL.Path
	switch {
	case strings.HasPrefix(path, "/service/rest/v1/repositories/") && r.Method == http.MethodGet:
		repo, ok := fn.repos[strings.TrimPrefix(path, "/service/rest/v1/repositories/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeTestJSON(w, repo)

	case path == "/service/rest/v1/search" && r.Method == http.MethodGet:
		q := r.URL.Query()
		var matches []ComponentSummary
		for _, c := range fn.components[q.Get("repository")] {
			if name := q.Get("name"); name == "" || strings.EqualFold(name, c.Name) {
				matches = append(matches, c)
			}
		}
		start, _ := strconv.Atoi(q.Get("continuationToken"))
		end := min(start+fn.pageSize, len(matches))
		page := ListComponentResponse{Items: matches[start:end]}
		if end < len(matches) {
			token := strconv.Itoa(end)
			page.ContinuationToken = &token
		}
		writeTestJSON(w, page)

	case strings.HasPrefix(path, "/service/rest/v1/assets/") && r.Method == http.MethodDelete:
		id := strings.TrimPrefix(path, "/service/rest/v1/assets/")
		if fn.failDelete[id] {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		fn.deleted = append(fn.deleted, id)
		w.WriteHeader(http.StatusNoContent)

	case path == "/service/rest/v1/tasks" && r.Method == http.MethodGet:
		writeTestJSON(w, tasks.ListTasksResponse{Items: fn.tasks})

	case strings.HasPrefix(path, "/service/rest/v1/tasks/") && strings.HasSuffix(path, "/run") && r.Method == http.MethodPost:
		fn.taskRuns++
		w.WriteHeader(http.StatusNoContent)

	default:
		http.NotFound(w, r)
	}
}

func writeTestJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (fn *cleanupFakeNexus) deletedIDs() []string {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	out := append([]string(nil), fn.deleted...)
	sort.Strings(out)
	return out
}

func (fn *cleanupFakeNexus) reindexCount() int {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	return fn.taskRuns
}

// yumFixture is a yum repo with two packages of three versions each, plus a single-version one.
func yumFixture(fn *cleanupFakeNexus) {
	fn.addRepo("yumLocal", "yum", "hosted",
		comp("nx", "1.7.0-1", "nx-1.7.0-1.x86_64.rpm"),
		comp("stubber", "2.0.0-1", "stubber-2.0.0-1.x86_64.rpm"),
		comp("nx", "1.6.0-1", "nx-1.6.0-1.x86_64.rpm"),
		comp("stubber", "1.9.0-1", "stubber-1.9.0-1.x86_64.rpm"),
		comp("nx", "1.5.0-1", "nx-1.5.0-1.x86_64.rpm"),
		comp("stubber", "1.8.0-1", "stubber-1.8.0-1.x86_64.rpm"),
		comp("lonely", "0.1.0-1", "lonely-0.1.0-1.x86_64.rpm"),
	)
}

// ---- CleanupAssets ---------------------------------------------------------

func TestCleanupAssets_NamedPackage(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)

	if ce := CleanupAssets("yumLocal", []string{"nx"}); ce != nil {
		t.Fatalf("CleanupAssets: %v", ce)
	}
	want := []string{"nx-1.5.0-1.x86_64.rpm", "nx-1.6.0-1.x86_64.rpm"}
	if got := fn.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted %v, want %v", got, want)
	}
	if n := fn.reindexCount(); n != 1 {
		t.Fatalf("reindexed %d times, want exactly once", n)
	}
}

func TestCleanupAssets_SeveralPackages(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)

	if ce := CleanupAssets("yumLocal", []string{"nx", "stubber", "NX"}); ce != nil {
		t.Fatalf("CleanupAssets: %v", ce)
	}
	want := []string{"nx-1.5.0-1.x86_64.rpm", "nx-1.6.0-1.x86_64.rpm", "stubber-1.8.0-1.x86_64.rpm", "stubber-1.9.0-1.x86_64.rpm"}
	if got := fn.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted %v, want %v", got, want)
	}
}

func TestCleanupAssets_AllPackages(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)

	if ce := CleanupAssets("yumLocal", nil); ce != nil {
		t.Fatalf("CleanupAssets: %v", ce)
	}
	want := []string{"nx-1.5.0-1.x86_64.rpm", "nx-1.6.0-1.x86_64.rpm", "stubber-1.8.0-1.x86_64.rpm", "stubber-1.9.0-1.x86_64.rpm"}
	if got := fn.deletedIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted %v, want %v", got, want)
	}
	if n := fn.reindexCount(); n != 1 {
		t.Fatalf("reindexed %d times, want exactly once", n)
	}
}

func TestCleanupAssets_AlpineIsNotReindexed(t *testing.T) {
	fn := newCleanupFixture(t)
	fn.addRepo("apkLocal", "alpine", "hosted",
		comp("nx", "1.1-r0", "edge/main/x86_64/nx-1.1-r0.apk"),
		comp("nx", "1.0-r0", "edge/main/x86_64/nx-1.0-r0.apk"),
	)

	if ce := CleanupAssets("apkLocal", nil); ce != nil {
		t.Fatalf("CleanupAssets: %v", ce)
	}
	if got := fn.deletedIDs(); !reflect.DeepEqual(got, []string{"edge/main/x86_64/nx-1.0-r0.apk"}) {
		t.Fatalf("deleted %v", got)
	}
	if n := fn.reindexCount(); n != 0 {
		t.Fatalf("alpine repos must not be reindexed, got %d run(s)", n)
	}
}

func TestCleanupAssets_DryRunDeletesNothing(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)
	CleanupDryRun = true

	if ce := CleanupAssets("yumLocal", nil); ce != nil {
		t.Fatalf("CleanupAssets: %v", ce)
	}
	if got := fn.deletedIDs(); len(got) != 0 {
		t.Fatalf("dry run deleted %v", got)
	}
	if n := fn.reindexCount(); n != 0 {
		t.Fatalf("dry run reindexed %d time(s)", n)
	}
}

func TestCleanupAssets_NothingToClean(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)

	if ce := CleanupAssets("yumLocal", []string{"lonely"}); ce != nil {
		t.Fatalf("CleanupAssets: %v", ce)
	}
	if got := fn.deletedIDs(); len(got) != 0 {
		t.Fatalf("deleted %v, want nothing", got)
	}
	if n := fn.reindexCount(); n != 0 {
		t.Fatalf("reindexed %d time(s) with nothing deleted", n)
	}
}

func TestCleanupAssets_BlankPackageNamesNeverMeanAll(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)

	if ce := CleanupAssets("yumLocal", []string{"", "  "}); ce == nil {
		t.Fatal("expected an error for blank package names")
	}
	if got := fn.deletedIDs(); len(got) != 0 {
		t.Fatalf("blank package names deleted %v", got)
	}
}

func TestCleanupAssets_MissingPackages(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)

	// One missing package among found ones is skipped.
	if ce := CleanupAssets("yumLocal", []string{"typo", "nx"}); ce != nil {
		t.Fatalf("CleanupAssets: %v", ce)
	}
	if got := fn.deletedIDs(); len(got) != 2 {
		t.Fatalf("deleted %v, want nx's two older versions", got)
	}

	// None found is an error.
	if ce := CleanupAssets("yumLocal", []string{"typo", "othertypo"}); ce == nil {
		t.Fatal("expected an error when none of the packages exist")
	}
}

func TestCleanupAssets_RefusedRepositories(t *testing.T) {
	fn := newCleanupFixture(t)
	fn.addRepo("rawLocal", "raw", "hosted", comp("a/nx-1.0.bin", "", "a/nx-1.0.bin"), comp("a/nx-0.9.bin", "", "a/nx-0.9.bin"))
	fn.addRepo("dockerLocal", "docker", "hosted", comp("img", "v2", "v2/img/manifests/v2"), comp("img", "v1", "v2/img/manifests/v1"))
	fn.addRepo("yumGroup", "yum", "group", comp("nx", "1.7.0-1", "nx-1.7.0-1.x86_64.rpm"), comp("nx", "1.6.0-1", "nx-1.6.0-1.x86_64.rpm"))

	for _, repo := range []string{"rawLocal", "dockerLocal", "yumGroup", "doesNotExist"} {
		if ce := CleanupAssets(repo, nil); ce == nil {
			t.Errorf("CleanupAssets(%q): expected an error", repo)
		}
	}
	if got := fn.deletedIDs(); len(got) != 0 {
		t.Fatalf("refused repositories had assets deleted: %v", got)
	}
}

func TestCleanupAssets_DeleteFailureStillReindexes(t *testing.T) {
	fn := newCleanupFixture(t)
	yumFixture(fn)
	fn.failDelete["nx-1.6.0-1.x86_64.rpm"] = true

	if ce := CleanupAssets("yumLocal", []string{"nx"}); ce == nil {
		t.Fatal("expected the failed deletion to be reported")
	}
	// Targets are processed in name order: 1.5.0 goes before the failing 1.6.0.
	if got := fn.deletedIDs(); !reflect.DeepEqual(got, []string{"nx-1.5.0-1.x86_64.rpm"}) {
		t.Fatalf("deleted %v", got)
	}
	if n := fn.reindexCount(); n != 1 {
		t.Fatalf("a partial cleanup must still reindex, got %d run(s)", n)
	}
}
