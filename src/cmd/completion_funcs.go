// nxtools
// Original filename: src/cmd/completion_funcs.go
// Dynamic shell completion: the functions behind the commands' ValidArgsFunction and flag
// completions, offering the server's repository/blobstore/package names and task IDs, and the
// local environment files, on TAB.
//
// The scripts from `nxtools completion {bash|zsh}` call `nxtools __complete <words>` on every TAB;
// cobra then parses that command line (so -e/--env typed on it selects the server queried) and
// calls the completion function of the command being completed. Whatever goes to stdout is read
// by the shell as candidates, so nothing here may print to stdout: errors go to stderr (ignored
// by the shell, but shown when running `nxtools __complete ...` by hand to debug).

package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"nxtools/assets"
	"nxtools/blobstores"
	"nxtools/repositories"
	"nxtools/rest"
	"nxtools/tasks"

	cerr "github.com/jeanfrancoisgratton/customError/v3"
	"github.com/spf13/cobra"
)

// completionTimeoutSeconds replaces the REST client's fast-fail timeout (30s by default) while
// completing: an unreachable server must not freeze the shell for that long on every TAB.
const completionTimeoutSeconds = 5

// nameInfo is one completion candidate, with an optional description shown by the shell
type nameInfo struct {
	Name string
	Desc string
}

// nameLister fetches one kind of names; args are the positional arguments typed so far
type nameLister func(args []string) ([]nameInfo, *cerr.CustomError)

// completeNames completes one argument with the names list returns that start with what was typed
// so far, sorted
func completeNames(list nameLister) cobra.CompletionFunc {
	return func(_ *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		rest.FastFailTimeoutSeconds = completionTimeoutSeconds
		names, err := list(args)
		if err != nil {
			cobra.CompErrorln(err.ErrorNoColor())
			return nil, cobra.ShellCompDirectiveError
		}
		sort.SliceStable(names, func(i, j int) bool { return names[i].Name < names[j].Name })
		var comps []cobra.Completion
		for _, n := range names {
			if !strings.HasPrefix(n.Name, toComplete) {
				continue
			}
			if n.Desc != "" {
				comps = append(comps, cobra.CompletionWithDesc(n.Name, n.Desc))
			} else {
				comps = append(comps, n.Name)
			}
		}
		return comps, cobra.ShellCompDirectiveNoFileComp
	}
}

// listRepositories lists the server's repositories, described by format and type ("apt hosted")
func listRepositories([]string) ([]nameInfo, *cerr.CustomError) {
	repos, err := repositories.FetchRepositories()
	if err != nil {
		return nil, err
	}
	names := make([]nameInfo, 0, len(repos))
	for _, r := range repos {
		names = append(names, nameInfo{Name: r.Name, Desc: strings.TrimSpace(r.Format + " " + r.Type)})
	}
	return names, nil
}

// listBlobstores lists the server's blob stores, described by type
func listBlobstores([]string) ([]nameInfo, *cerr.CustomError) {
	blobs, err := blobstores.ListBlobs(false)
	if err != nil {
		return nil, err
	}
	names := make([]nameInfo, 0, len(blobs))
	for _, b := range blobs {
		names = append(names, nameInfo{Name: b.Name, Desc: b.Type})
	}
	return names, nil
}

// listPackages lists the packages of the repository given as first argument, described by their
// latest version
func listPackages(args []string) ([]nameInfo, *cerr.CustomError) {
	if len(args) == 0 {
		return nil, nil
	}
	packages, err := assets.ListPackages(args[0])
	if err != nil {
		return nil, err
	}
	names := make([]nameInfo, 0, len(packages))
	for _, p := range packages {
		desc := ""
		if p.LatestVersion != "" {
			desc = "latest: " + p.LatestVersion
		}
		names = append(names, nameInfo{Name: p.Name, Desc: desc})
	}
	return names, nil
}

// Task state filters, so that e.g. `task stop` only offers running tasks
func isTaskRunning(t tasks.TaskSummary) bool    { return strings.EqualFold(t.CurrentState, "RUNNING") }
func isTaskNotRunning(t tasks.TaskSummary) bool { return !isTaskRunning(t) }

// listTasks lists the IDs of the server's tasks that keep accepts (nil keeps them all), described
// by name: task IDs are opaque, the name is what tells them apart
func listTasks(keep func(tasks.TaskSummary) bool) nameLister {
	return func([]string) ([]nameInfo, *cerr.CustomError) {
		items, err := tasks.ListTasks(false, false)
		if err != nil {
			return nil, err
		}
		var names []nameInfo
		for _, t := range items {
			if keep == nil || keep(t) {
				names = append(names, nameInfo{Name: t.ID, Desc: t.Name})
			}
		}
		return names, nil
	}
}

// listEnvFiles lists the environment files in $HOME/.config/JFG/nxtools, as `env list` does
func listEnvFiles([]string) ([]nameInfo, *cerr.CustomError) {
	entries, err := os.ReadDir(filepath.Join(os.Getenv("HOME"), ".config", "JFG", "nxtools"))
	if err != nil {
		return nil, &cerr.CustomError{Title: "Unable to read config directory", Message: err.Error()}
	}
	var names []nameInfo
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, nameInfo{Name: e.Name()})
		}
	}
	return names, nil
}

var (
	repositoryNames   = completeNames(listRepositories)
	blobstoreNames    = completeNames(listBlobstores)
	packageNames      = completeNames(listPackages)
	envFileNames      = completeNames(listEnvFiles)
	allTaskIDs        = completeNames(listTasks(nil))
	runningTaskIDs    = completeNames(listTasks(isTaskRunning))
	notRunningTaskIDs = completeNames(listTasks(isTaskNotRunning))
)

// noCompletion offers nothing, not even files: for new names, asset IDs, URLs and free text
var noCompletion = cobra.NoFileCompletions

// fileCompletion lets the shell complete local file names
func fileCompletion(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveDefault
}

// dirCompletion lets the shell complete local directory names
func dirCompletion(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveFilterDirs
}

// withPrefix keeps the values that start with what was typed so far
func withPrefix(values []string, toComplete string) []cobra.Completion {
	var comps []cobra.Completion
	for _, v := range values {
		if strings.HasPrefix(v, toComplete) {
			comps = append(comps, v)
		}
	}
	return comps
}

// fixedValues completes a flag that takes one of a fixed set of values
func fixedValues(values ...string) cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return withPrefix(values, toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// repoFormats completes `repo create --format` with the formats nxtools can create for the
// --type given (hosted by default)
func repoFormats(_ *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return withPrefix(repositories.SupportedFormatNames(repositories.RepoType), toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeArgs completes positional arguments with one completion function per position;
// arguments past the last one get no completion at all
func completeArgs(perArg ...cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) >= len(perArg) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return perArg[len(args)](cmd, args, toComplete)
	}
}

// completeVariadic is completeArgs, except that its last completion function also covers every
// argument after it, without offering again the names already typed (`task rm a b <TAB>` skips a and b)
func completeVariadic(perArg ...cobra.CompletionFunc) cobra.CompletionFunc {
	last := len(perArg) - 1
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) < last {
			return perArg[len(args)](cmd, args, toComplete)
		}
		comps, directive := perArg[last](cmd, args, toComplete)
		typed := args[last:]
		var kept []cobra.Completion
		for _, c := range comps {
			name, _, _ := strings.Cut(c, "\t")
			if !slices.Contains(typed, name) {
				kept = append(kept, c)
			}
		}
		return kept, directive
	}
}

// mustRegisterFlagCompletion registers a flag's completion function; it can only fail on a
// programming error (unknown flag), caught by the tests
func mustRegisterFlagCompletion(cmd *cobra.Command, flag string, fn cobra.CompletionFunc) {
	if err := cmd.RegisterFlagCompletionFunc(flag, fn); err != nil {
		panic(err)
	}
}
