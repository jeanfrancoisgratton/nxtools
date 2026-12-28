// nxtools
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original timestamp: 2026/12/28
// Original filename: src/assets/cleanup.go

package assets

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	pathlib "path"
	"sort"
	"strings"

	"nxtools/repositories"
	"nxtools/rest"
	"nxtools/shared"
	"nxtools/tasks"

	cerr "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v6/terminalfx"
)

// cleanupUnsupportedFormats lists repository formats where "every version but the latest" has
// no reliable meaning. Cleanup refuses them outright rather than guessing which files to delete.
var cleanupUnsupportedFormats = map[string]string{
	"raw":    "raw repositories carry no package version metadata (every file is its own component)",
	"docker": "docker image tags are not ordered versions",
}

// cleanupTarget is one asset slated for deletion, along with the version it belongs to.
type cleanupTarget struct {
	Asset   shared.AssetSummary
	Version string
}

// CleanupAssets deletes every asset of the named packages in repoName, except those belonging to
// the latest version of each package. With no package names, every package of the repository is
// cleaned up.
//
// The latest version is resolved the same way as `assets ls -l`: the component search is sorted
// by version, latest first, and the first version seen for a package is the one kept. That
// resolution is done independently per architecture and per directory (see assetVariant), so the
// newest amd64 build never gets an older-but-latest arm64 build deleted, nor does a package
// published in edge/main get its v3.20/main counterpart deleted.
func CleanupAssets(repoName string, packages []string) *cerr.CustomError {
	repoName = strings.TrimSpace(repoName)
	if repoName == "" {
		return &cerr.CustomError{Title: "Missing parameters", Message: "repository name is required"}
	}

	// A blank package name (e.g. an unset shell variable) must never silently turn into the
	// "clean up every package" mode.
	names := uniquePackageNames(packages)
	if len(packages) > 0 && len(names) == 0 {
		return &cerr.CustomError{Title: "Invalid parameters", Message: "package names cannot be blank"}
	}

	repo, err := repositories.GetRepositorySummary(repoName)
	if err != nil {
		return err
	}
	format := strings.ToLower(strings.TrimSpace(repo.Format))
	if reason, unsupported := cleanupUnsupportedFormats[format]; unsupported {
		return &cerr.CustomError{Title: "Unsupported repository format",
			Message: "cleanup is not supported for " + format + " repositories: " + reason}
	}
	if strings.EqualFold(strings.TrimSpace(repo.Type), "group") {
		return &cerr.CustomError{Title: "Unsupported repository type",
			Message: repoName + " is a group repository; run the cleanup against its member repositories instead"}
	}

	c, err := rest.NewClientFromEnvFile(shared.Envfile)
	if err != nil {
		return err
	}

	components, err := cleanupCandidates(c, repoName, names)
	if err != nil {
		return err
	}

	targets, nKept := selectCleanupTargets(format, components)
	if len(targets) == 0 {
		if !shared.QuietOutput {
			fmt.Println(hftx.InfoSign("Nothing to clean up in " + hftx.Green(repoName) + ": only the latest version of each package is present"))
		}
		return nil
	}

	sort.SliceStable(targets, func(i, j int) bool {
		return displayAssetName(targets[i].Asset) < displayAssetName(targets[j].Asset)
	})

	// Like `assets ls`, a dry run is a listing: it is shown even with -q.
	if CleanupDryRun {
		for _, t := range targets {
			fmt.Println(hftx.InfoSign("Would delete " + hftx.Yellow(displayAssetName(t.Asset)) + " (version " + t.Version + ")"))
		}
		fmt.Println(hftx.InfoSign(fmt.Sprintf("Dry run: %d asset(s) would be deleted from %s, %d latest asset(s) kept",
			len(targets), hftx.Green(repoName), nKept)))
		return nil
	}

	nDeleted, delErr := deleteCleanupTargets(c, repoName, targets)

	// yum/apt do not rebuild their metadata on their own: without a reindex, their indexes would
	// keep advertising the packages just deleted. This also runs after a partial failure, since
	// whatever was deleted before it is gone all the same. A failed reindex does not undo the
	// deletions, so it is surfaced as a warning rather than an error.
	if nDeleted > 0 && formatsNeedingReindex[format] {
		if re := tasks.ReindexRepo(repoName); re != nil && !shared.QuietOutput {
			fmt.Println(hftx.WarningSign("Cleanup deleted assets, but reindexing " + repoName + " failed: " + re.Error()))
		}
	}
	if delErr != nil {
		return delErr
	}

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign(fmt.Sprintf("Cleanup of %s is complete: %d asset(s) deleted, %d latest asset(s) kept",
			hftx.Green(repoName), nDeleted, nKept)))
	}
	return nil
}

// uniquePackageNames trims the package names, drops blank ones and removes duplicates
// (case-insensitively, matching how searchComponentsByPackage compares names).
func uniquePackageNames(packages []string) []string {
	seen := make(map[string]struct{}, len(packages))
	names := make([]string, 0, len(packages))
	for _, p := range packages {
		p = strings.TrimSpace(p)
		key := strings.ToLower(p)
		if p == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		names = append(names, p)
	}
	return names
}

// cleanupCandidates returns the components to consider for cleanup, sorted by version (latest
// first) within each package: every component of the repository when names is empty, otherwise
// the components of the named packages. A named package that isn't found is reported and
// skipped; it is an error only if none of them is found.
func cleanupCandidates(c *rest.Client, repoName string, names []string) ([]ComponentSummary, *cerr.CustomError) {
	if len(names) == 0 {
		return searchRepositoryComponents(c, repoName)
	}

	var all []ComponentSummary
	found := 0
	for _, name := range names {
		components, err := searchComponentsByPackage(c, name, repoName)
		if err != nil {
			return nil, err
		}
		if len(components) == 0 {
			if !shared.QuietOutput {
				fmt.Println(hftx.WarningSign("Package " + hftx.Red(name) + " not found in " + hftx.Red(repoName) + ", skipping"))
			}
			continue
		}
		found++
		all = append(all, components...)
	}

	if found == 0 {
		return nil, &cerr.CustomError{Title: "Package not found",
			Message: fmt.Sprintf("none of the given packages were found in repository %q", repoName)}
	}
	return all, nil
}

// searchRepositoryComponents lists every component of a repository through the search API,
// sorted by version (latest first), as listLatestAssets does.
func searchRepositoryComponents(c *rest.Client, repoName string) ([]ComponentSummary, *cerr.CustomError) {
	var all []ComponentSummary
	var continuationToken string

	for {
		q := url.Values{}
		q.Set("repository", repoName)
		q.Set("sort", "version")
		if continuationToken != "" {
			q.Set("continuationToken", continuationToken)
		}

		resp, err := c.Do(context.Background(), http.MethodGet, "/service/rest/v1/search", q, nil, nil)
		if err != nil {
			return nil, err
		}

		var payload ListComponentResponse
		decodeErr := decodePackageSearchResponse(resp, &payload)
		resp.Body.Close()
		if decodeErr != nil {
			return nil, decodeErr
		}

		// Never trust the search to stay within the repository: anything returned from another
		// repository would otherwise end up deleted from there.
		for _, component := range payload.Items {
			if strings.EqualFold(strings.TrimSpace(component.Repository), repoName) {
				all = append(all, component)
			}
		}

		if payload.ContinuationToken == nil || strings.TrimSpace(*payload.ContinuationToken) == "" {
			break
		}
		continuationToken = strings.TrimSpace(*payload.ContinuationToken)
	}

	return all, nil
}

// selectCleanupTargets picks, from components sorted by version (latest first), the assets that
// do not belong to the latest version of their package. It also returns how many package assets
// are kept.
//
// The decision is made per asset "slot": the package identity (buildComponentIdentityKey) plus
// the asset's variant (assetVariant: directory and architecture). The first version seen for a
// slot is its latest; assets of that same version are kept, assets of any other version deleted.
//
// Only assets relevant to the repository format (shouldIncludeAsset) take part in that decision.
// A component's other assets (if any) are deleted along with it only when none of its package
// assets is kept, so they never outlive the version they belong to, nor vanish from under it.
func selectCleanupTargets(repoFormat string, components []ComponentSummary) ([]cleanupTarget, int) {
	latest := make(map[string]string)
	var targets []cleanupTarget
	nKept := 0

	for _, component := range components {
		version := strings.TrimSpace(component.Version)
		identity := buildComponentIdentityKey(component)

		var stale, extras []shared.AssetSummary
		keptAny := false
		for _, asset := range component.Assets {
			if !shouldIncludeAsset(repoFormat, asset) {
				extras = append(extras, asset)
				continue
			}

			slot := identity + "|" + assetVariant(asset, version)
			if latestVersion, seen := latest[slot]; !seen {
				latest[slot] = version
			} else if latestVersion != version {
				stale = append(stale, asset)
				continue
			}
			keptAny = true
			nKept++
		}

		if len(stale) == 0 {
			continue
		}
		if !keptAny {
			stale = append(stale, extras...)
		}
		for _, asset := range stale {
			targets = append(targets, cleanupTarget{Asset: asset, Version: version})
		}
	}

	return targets, nKept
}

// assetVariant identifies which slot of a package an asset fills, regardless of its version: the
// directory it lives in (minus any path segment equal to the version, as in maven's .../1.0/...)
// and the architecture encoded in its filename. Builds of a package for different architectures
// (e.g. alpine's edge/main/x86_64 vs edge/main/aarch64, apt's _amd64.deb vs _arm64.deb), or
// published under different alpine branches/sections, are thus cleaned up independently.
func assetVariant(asset shared.AssetSummary, version string) string {
	p := strings.Trim(strings.TrimSpace(asset.Path), "/")

	var segments []string
	for _, segment := range strings.Split(pathlib.Dir(p), "/") {
		if segment == "" || segment == "." || (version != "" && segment == version) {
			continue
		}
		segments = append(segments, segment)
	}

	return strings.Join(segments, "/") + "|" + filenameArchitecture(pathlib.Base(p))
}

// filenameArchitecture extracts the architecture from package filenames that encode it:
// name-version-release.ARCH.rpm and name_version_ARCH.deb/.udeb. Other formats either carry it
// in the directory (alpine) or have no notion of it; an empty string is returned for them.
func filenameArchitecture(basename string) string {
	name := strings.ToLower(strings.TrimSpace(basename))
	ext := pathlib.Ext(name)
	stem := strings.TrimSuffix(name, ext)

	var sep string
	switch ext {
	case ".rpm":
		sep = "."
	case ".deb", ".udeb":
		sep = "_"
	default:
		return ""
	}

	if i := strings.LastIndex(stem, sep); i >= 0 {
		return stem[i+1:]
	}
	return ""
}

// deleteCleanupTargets deletes the targets one by one, stopping at the first failure. It returns
// how many assets were actually deleted.
func deleteCleanupTargets(c *rest.Client, repoName string, targets []cleanupTarget) (int, *cerr.CustomError) {
	nDeleted := 0
	for _, t := range targets {
		name := displayAssetName(t.Asset)
		if err := deleteAssetByID(c, t.Asset.ID); err != nil {
			if !shared.QuietOutput {
				fmt.Println(hftx.ErrorSign("Failed to delete " + hftx.Red(name) + " from " + hftx.Red(repoName)))
			}
			return nDeleted, err
		}
		nDeleted++
		if !shared.QuietOutput {
			fmt.Println(hftx.EnabledSign("Deleted " + hftx.Green(name) + " (version " + t.Version + ")"))
		}
	}
	return nDeleted, nil
}
