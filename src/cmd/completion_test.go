// nxtools
// Original filename: src/cmd/completion_test.go
// Shell completion, end to end through cobra's hidden __complete command, against in-process
// fake Nexus servers (httptest).

package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"nxtools/assets"
	"nxtools/blobstores"
	"nxtools/env"
	"nxtools/repositories"
	"nxtools/rest"
	"nxtools/shared"
	"nxtools/tasks"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// ---- fake Nexus ------------------------------------------------------------

type completionNexus struct {
	url        string
	repos      []repositories.RepositorySummary
	blobs      []blobstores.BlobStoreSummary
	tasks      []tasks.TaskSummary
	components []assets.ComponentSummary
	failBlobs  bool
	requests   atomic.Int32
}

func newCompletionNexus(t *testing.T) *completionNexus {
	t.Helper()
	fn := &completionNexus{}
	srv := httptest.NewServer(http.HandlerFunc(fn.handle))
	t.Cleanup(srv.Close)
	fn.url = srv.URL
	return fn
}

func (fn *completionNexus) handle(w http.ResponseWriter, r *http.Request) {
	fn.requests.Add(1)
	var payload any
	switch r.URL.Path {
	case "/service/rest/v1/repositories":
		payload = fn.repos
	case "/service/rest/v1/blobstores":
		if fn.failBlobs {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		payload = fn.blobs
	case "/service/rest/v1/tasks":
		payload = tasks.ListTasksResponse{Items: fn.tasks}
	case "/service/rest/v1/search":
		var items []assets.ComponentSummary
		for _, c := range fn.components {
			if c.Repository == r.URL.Query().Get("repository") {
				items = append(items, c)
			}
		}
		payload = assets.ListComponentResponse{Items: items}
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func component(repo, format, name, version string) assets.ComponentSummary {
	return assets.ComponentSummary{Repository: repo, Format: format, Name: name, Version: version}
}

// completionFixture sets up two servers: the default one (defaultEnv.json) and a "lab" one
// (lab.json), to check that -e typed on the command line selects the server queried
func completionFixture(t *testing.T) (main, lab *completionNexus) {
	t.Helper()

	main = newCompletionNexus(t)
	main.repos = []repositories.RepositorySummary{
		{Name: "yumLocal", Format: "yum", Type: "hosted"},
		{Name: "aptLocal", Format: "apt", Type: "hosted"},
		{Name: "rawLocal", Format: "raw", Type: "hosted"},
		{Name: "aptGroup", Format: "apt", Type: "group"},
	}
	main.blobs = []blobstores.BlobStoreSummary{{Name: "default", Type: "File"}, {Name: "aptStore", Type: "File"}, {Name: "s3store", Type: "S3"}}
	main.tasks = []tasks.TaskSummary{
		{ID: "t-1", Name: "_reindex_yumLocal", CurrentState: "WAITING"},
		{ID: "t-2", Name: "compact default", CurrentState: "RUNNING"},
		{ID: "t-3", Name: "cleanup", CurrentState: "WAITING"},
	}
	main.components = []assets.ComponentSummary{
		component("yumLocal", "yum", "nx", "1.7.0-1"),
		component("yumLocal", "yum", "stubber", "2.0.0-1"),
		component("yumLocal", "yum", "nx", "1.6.0-1"),
		component("yumLocal", "yum", "lonely", "0.1.0-1"),
		component("rawLocal", "raw", "dir/file-1.0.bin", ""),
	}

	lab = newCompletionNexus(t)
	lab.blobs = []blobstores.BlobStoreSummary{{Name: "labStore", Type: "File"}}

	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".config", "JFG", "nxtools")
	if err := os.MkdirAll(filepath.Join(cfgDir, "old.json"), 0755); err != nil { // a directory: not an env file
		t.Fatal(err)
	}
	for file, url := range map[string]string{"defaultEnv.json": main.url, "lab.json": lab.url} {
		b, _ := json.Marshal(env.EnvironmentStruct{NexusServerUrl: url, Username: "admin", Password: "admin123"})
		if err := os.WriteFile(filepath.Join(cfgDir, file), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "notes.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}

	savedTimeout := rest.FastFailTimeoutSeconds
	t.Cleanup(func() { rest.FastFailTimeoutSeconds = savedTimeout })
	return main, lab
}

// ---- helpers ---------------------------------------------------------------

func walk(c *cobra.Command, path []string, fn func(*cobra.Command, []string)) {
	for _, sub := range c.Commands() {
		p := append(append([]string{}, path...), sub.Name())
		fn(sub, p)
		walk(sub, p, fn)
	}
}

// resetFlags puts back every flag set by a previous run to its default: cobra keeps flag values
// (and the package variables bound to them, e.g. shared.Envfile) across Execute() calls
func resetFlags() {
	reset := func(fs *pflag.FlagSet) {
		fs.VisitAll(func(f *pflag.Flag) {
			if !f.Changed {
				return
			}
			if sv, ok := f.Value.(pflag.SliceValue); ok {
				_ = sv.Replace(nil)
			} else {
				_ = f.Value.Set(f.DefValue)
			}
			f.Changed = false
		})
	}
	reset(rootCmd.PersistentFlags())
	reset(rootCmd.Flags())
	walk(rootCmd, nil, func(c *cobra.Command, _ []string) {
		reset(c.PersistentFlags())
		reset(c.Flags())
	})
}

// complete runs what the shell runs on TAB, `nxtools __complete <words...>` (the last word being
// the one under completion), and returns the candidates (without descriptions) and the directive
func complete(t *testing.T, words ...string) ([]string, string) {
	t.Helper()
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetArgs(append([]string{cobra.ShellCompRequestCmd}, words...))
	err := rootCmd.Execute()
	rootCmd.SetOut(nil)
	rootCmd.SetArgs(nil)
	resetFlags()
	if err != nil {
		t.Fatalf("__complete %v: %v (output %q)", words, err, out.String())
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	directive := lines[len(lines)-1]
	if !strings.HasPrefix(directive, ":") {
		t.Fatalf("__complete %v: output %q does not end with the directive", words, out.String())
	}
	var names []string
	for _, l := range lines[:len(lines)-1] {
		name, _, _ := strings.Cut(l, "\t")
		names = append(names, name)
	}
	return names, directive
}

// ---- tests -----------------------------------------------------------------

func TestCompletionOffersServerResources(t *testing.T) {
	completionFixture(t)
	allRepos := []string{"aptGroup", "aptLocal", "rawLocal", "yumLocal"}
	allBlobs := []string{"aptStore", "default", "s3store"}

	cases := []struct {
		words []string
		want  []string
	}{
		// Repositories
		{[]string{"repo", "delete", ""}, allRepos},
		{[]string{"repo", "type", "a"}, []string{"aptGroup", "aptLocal"}},
		{[]string{"repo", "migrate", "yumLocal", "a"}, []string{"aptGroup", "aptLocal"}},
		{[]string{"migrate", "y"}, []string{"yumLocal"}},
		{[]string{"repo", "migrate", "yumLocal", "aptLocal", ""}, nil},
		{[]string{"assets", "ls", "y"}, []string{"yumLocal"}},
		{[]string{"upload", ""}, allRepos},
		// Packages of the repository given first; raw components are paths, not package names
		{[]string{"assets", "pkginfo", "yumLocal", ""}, []string{"lonely", "nx", "stubber"}},
		{[]string{"pkginfo", "yumLocal", "s"}, []string{"stubber"}},
		{[]string{"assets", "fetch", "yumLocal", "n"}, []string{"nx"}},
		{[]string{"assets", "pkginfo", "yumLocal", "nx", ""}, nil},
		{[]string{"assets", "pkginfo", "rawLocal", ""}, nil},
		{[]string{"assets", "cleanup", ""}, allRepos},
		{[]string{"assets", "cleanup", "yumLocal", "nx", ""}, []string{"lonely", "stubber"}},
		{[]string{"assets", "cleanup", "yumLocal", "nx", "lonely", "stubber", ""}, nil},
		// Blob stores
		{[]string{"blob", "rm", ""}, allBlobs},
		{[]string{"blob", "compact", "d"}, []string{"default"}},
		{[]string{"repo", "create", "--format", "yum", "newRepo", ""}, allBlobs},
		{[]string{"task", "create", "blob-compact", "myTask", ""}, allBlobs},
		// Tasks: only those the command can act on
		{[]string{"task", "run", ""}, []string{"t-1", "t-3"}},
		{[]string{"task", "stop", ""}, []string{"t-2"}},
		{[]string{"task", "delete", "t-1", ""}, []string{"t-2", "t-3"}},
		// Environment files
		{[]string{"env", "rm", ""}, []string{"defaultEnv.json", "lab.json"}},
		{[]string{"env", "info", "lab.json", ""}, []string{"defaultEnv.json"}},
		{[]string{"repo", "ls", "--env", "l"}, []string{"lab.json"}},
		// -e typed on the command line selects the server queried
		{[]string{"-e", "lab", "blob", "rm", ""}, []string{"labStore"}},
		// Flags with a fixed set of values
		{[]string{"repo", "create", "--type", ""}, []string{"hosted", "proxy", "group"}},
		{[]string{"repo", "create", "--writepolicy", "ALLOW"}, []string{"ALLOW", "ALLOW_ONCE"}},
		{[]string{"repo", "create", "--type", "proxy", "--format", ""}, nil},
		{[]string{"blob", "add", "--type", ""}, []string{"file"}},
		{[]string{"task", "create", "blob-compact", "--schedule", "w"}, []string{"weekly"}},
		{[]string{"task", "create", "blob-compact", "--notify", ""}, []string{"failure", "success+failure"}},
	}
	for _, c := range cases {
		got, _ := complete(t, c.words...)
		if !slices.Equal(got, c.want) {
			t.Errorf("nxtools %s<TAB> = %q; want %q", strings.Join(c.words, " "), got, c.want)
		}
	}
}

func TestCompletionOfRepoFormats(t *testing.T) {
	completionFixture(t)
	got, _ := complete(t, "repo", "create", "--format", "")
	if !slices.Equal(got, repositories.SupportedFormatNames("hosted")) {
		t.Errorf("repo create --format <TAB> = %q; want the hosted formats", got)
	}
	if !slices.Contains(got, "apt") || !slices.Contains(got, "yum") || slices.Contains(got, "cocoapods") {
		t.Errorf("repo create --format <TAB> = %q; want apt and yum, not cocoapods (no hosted support)", got)
	}
	if got, _ := complete(t, "repo", "create", "--format", "a"); !slices.Equal(got, []string{"alpine", "apt"}) {
		t.Errorf("repo create --format a<TAB> = %q; want alpine, apt", got)
	}
}

func TestCompletionDirectives(t *testing.T) {
	completionFixture(t)
	const noFiles, files, dirs = ":4", ":0", ":16"
	cases := []struct {
		words     []string
		directive string
	}{
		{[]string{"repo", "delete", ""}, noFiles},
		{[]string{"assets", "upload", "yumLocal", ""}, files},
		{[]string{"assets", "download", ""}, noFiles},
		{[]string{"assets", "download", "http://nexus/repository/x/y.rpm", ""}, files},
		{[]string{"assets", "info", ""}, noFiles},
		{[]string{"assets", "delete", ""}, noFiles},
		{[]string{"assets", "upload", "-d", ""}, noFiles},
		{[]string{"env", "list", ""}, dirs},
		{[]string{"env", "add", ""}, noFiles},
		{[]string{"repo", "create", "--keyfile", ""}, files},
		{[]string{"repo", "migrate", "--sign="}, dirs},
		{[]string{"blob", "add", "--path", ""}, noFiles},
		{[]string{"version", ""}, noFiles},
		// A parent command given a bogus argument must not fall back to file names
		{[]string{"repo", "bogus", ""}, noFiles},
	}
	for _, c := range cases {
		if _, directive := complete(t, c.words...); directive != c.directive {
			t.Errorf("nxtools %s<TAB> directive = %s; want %s", strings.Join(c.words, " "), directive, c.directive)
		}
	}
}

// A failing server yields no candidates, and nothing but the directive on stdout; completion
// also shortens the REST client's fast-fail timeout, so that an unreachable server doesn't
// freeze the shell for 30s on every TAB
func TestCompletionWithFailingServer(t *testing.T) {
	main, _ := completionFixture(t)
	main.failBlobs = true
	if got, directive := complete(t, "blob", "rm", ""); len(got) != 0 || directive != ":1" {
		t.Errorf("failing server: blob rm <TAB> = %q %s; want nothing, :1", got, directive)
	}
	if rest.FastFailTimeoutSeconds != completionTimeoutSeconds {
		t.Errorf("fast-fail timeout while completing = %ds; want %ds", rest.FastFailTimeoutSeconds, completionTimeoutSeconds)
	}
}

// Completing a command's name must not reach the server
func TestCompletionOfCommandNamesDoesNotQueryTheServer(t *testing.T) {
	main, _ := completionFixture(t)
	if got, _ := complete(t, "repo", "d"); !slices.Equal(got, []string{"delete"}) {
		t.Errorf("repo d<TAB> = %q; want delete", got)
	}
	if n := main.requests.Load(); n != 0 {
		t.Errorf("completing a command name sent %d request(s) to the server; want none", n)
	}
}

// Every runnable command must decide what its arguments complete to: without a ValidArgsFunction,
// the shell falls back to completing local file names, which is wrong for most of nxtools' commands
func TestEveryCommandHasCompletion(t *testing.T) {
	walk(rootCmd, nil, func(c *cobra.Command, path []string) {
		if c.Runnable() && !c.Hidden && c.ValidArgsFunction == nil {
			t.Errorf("nxtools %s has no ValidArgsFunction (use noCompletion if it takes no completable argument)", strings.Join(path, " "))
		}
	})
}

// shared.Envfile is bound to -e: make sure resetFlags really puts it back between completions
func TestCompletionResetsEnvFlag(t *testing.T) {
	completionFixture(t)
	complete(t, "-e", "lab", "blob", "rm", "")
	if shared.Envfile != "defaultEnv.json" {
		t.Fatalf("shared.Envfile = %q after a completion with -e lab; want it reset", shared.Envfile)
	}
}
