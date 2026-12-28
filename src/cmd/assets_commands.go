// nxtools
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original timestamp: 2026/03/11
// Original filename: src/cmd/assets_commands.go

package cmd

import (
	"fmt"
	"os"

	"nxtools/assets"
	"nxtools/shared"

	hftx "github.com/jeanfrancoisgratton/helperFunctions/v6/terminalfx"
	"github.com/spf13/cobra"
)

var assetsCmd = &cobra.Command{
	Use:     "assets",
	Aliases: []string{"asset"},
	Example: "nxtools assets list myRepo\n" +
		"  nxtools assets upload myRepo /path/to/package.deb\n" +
		"  nxtools assets download ASSET_URL /path/to/dest\n" +
		"  nxtools assets fetch myRepo myPackage\n" +
		"  nxtools assets info ASSET_ID\n" +
		"  nxtools assets pkginfo myRepo myPackage\n" +
		"  nxtools assets delete ASSET_ID [ASSET_ID2 ...]\n" +
		"  nxtools assets cleanup myRepo [myPackage1 myPackage2 ...]",
	Short: "Asset-related sub-command",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Valid subcommands are: { list | info | upload }")
	},
}

var assetsListCmd = &cobra.Command{
	Use:     "list REPO_NAME",
	Aliases: []string{"ls"},
	Example: "nxtools assets list [-e defaultEnv.json] my-repository [--latest]",
	Args:    cobra.ExactArgs(1),
	Short:   "Lists all assets from a repository",
	Run: func(cmd *cobra.Command, args []string) {
		if _, err := assets.ListAssets(args[0], assets.LatestAssetsOnly, true); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var assetInfoCmd = &cobra.Command{
	Use:     "info ASSET_ID",
	Example: "nxtools assets info [-e defaultEnv.json] ASSET_ID",
	Args:    cobra.ExactArgs(1),
	Short:   "Provides information on an asset",
	Run: func(cmd *cobra.Command, args []string) {
		if err := assets.AssetInformation(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var assetsUploadCmd = &cobra.Command{
	Use:     "upload REPO_NAME FILE_NAME",
	Aliases: []string{"push"},
	Example: "nxtools assets upload [-e defaultEnv.json] [-r] REPO_NAME /path/to/file",
	Args:    cobra.ExactArgs(2),
	Short:   "Uploads a file to a supported hosted repository",
	Run: func(cmd *cobra.Command, args []string) {
		if err := assets.UploadAsset(args[0], args[1], assets.UploadDirectory); err != nil {
			fmt.Println(err.Error())
			os.Exit(1)
		}
		if assets.ReindexRepo && !shared.QuietOutput {
			fmt.Println(hftx.WarningSign("-r/--reindex no longer has any effect and will be removed in a future version"))
		}
	},
}

var assetsDownloadCmd = &cobra.Command{
	Use:     "download URL DEST_FILE",
	Aliases: []string{"get"},
	Example: "nxtools assets download [-e defaultEnv.json] ASSET_URL /PATH/TO/FILE",
	Args:    cobra.MinimumNArgs(1),
	Short:   "Downloads a file from a supported hosted repository",
	Run: func(cmd *cobra.Command, args []string) {
		destfile := ""
		if len(args) == 2 {
			destfile = args[1]
		}
		if err := assets.DownloadAsset(args[0], destfile); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var assetsLatestCmd = &cobra.Command{
	Use:     "fetch REPO_NAME PKG_NAME",
	Example: "nxtools assets fetch [-e defaultEnv.json] REPO_NAME PKG_NAME",
	Args:    cobra.ExactArgs(2),
	Short:   "Downloads the latest version of a package from a repository",
	Long: `This subcommand downloads the latest version of the named package from the given repository.
Unlike "download", it takes a package name (not a URL): it resolves the latest version and
saves its asset(s) to the current directory.`,
	Run: func(cmd *cobra.Command, args []string) {
		if err := assets.FetchLatestAsset(args[0], args[1]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var assetsDeleteCmd = &cobra.Command{
	Use:     "delete ASSET_ID1 [ASSET_ID2 ...]",
	Aliases: []string{"rm"},
	Example: "nxtools assets delete [-e defaultEnv.json] ASSET_ID [ASSET_ID2 ...]",
	Args:    cobra.MinimumNArgs(1),
	Short:   "Deletes one or more assets from a repository",
	Run: func(cmd *cobra.Command, args []string) {
		if err := assets.DeleteAssets(args); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var assetsCleanupCmd = &cobra.Command{
	Use:     "cleanup REPO_NAME [PKG_NAME1 PKG_NAME2 ...]",
	Example: "nxtools assets cleanup [-e defaultEnv.json] [-n] REPO_NAME [PKG_NAME1 PKG_NAME2 ...]",
	Args:    cobra.MinimumNArgs(1),
	Short:   "Deletes all but the latest version of one or more packages in a repository",
	Long: `This subcommand deletes every asset of the named packages, except those of their latest version.
If no package name is given, every package in the repository is cleaned up.
The latest version is resolved as with "assets ls -l", separately for each architecture and directory
(e.g. alpine branch/section), so an older build that is still the latest of its own architecture is kept.
yum and apt repositories are reindexed afterwards. raw and docker repositories are not supported.`,
	Run: func(cmd *cobra.Command, args []string) {
		if err := assets.CleanupAssets(args[0], args[1:]); err != nil {
			fmt.Println(err.Error())
			os.Exit(1)
		}
	},
}

var assetsComponentInfoCmd = &cobra.Command{
	Use:     "pkginfo REPO_NAME PKG_NAME",
	Example: "nxtools assets pkginfo [-e defaultEnv.json] REPO_NAME PKG_NAME",
	Args:    cobra.ExactArgs(2),
	Short:   "Fetches information about a package from a given repository",
	Long: `This subcommand relies on the component API endpoint and thus needs a package name (not an asset ID),
and the name of the repository where the package is housed.`,
	Run: func(cmd *cobra.Command, args []string) {
		if _, err := assets.PackageInfo(args[0], args[1], true); err != nil {
			fmt.Println(err.Error())
		}
	},
}

func init() {
	assetsCmd.AddCommand(assetsListCmd, assetInfoCmd, assetsUploadCmd, assetsDownloadCmd, assetsLatestCmd, assetsDeleteCmd, assetsComponentInfoCmd, assetsCleanupCmd)

	assetsListCmd.Flags().BoolVarP(&assets.LatestAssetsOnly, "latest", "l", false, "Only list the latest version of each logical asset/component")
	assetsListCmd.Flags().BoolVarP(&assets.AlternateInfo, "alternate", "a", false, "Show alternate asset information")
	assetsUploadCmd.Flags().StringVarP(&assets.UploadDirectory, "directory", "d", "/", "Target directory inside the repository (defaults inferred for raw and yum); for alpine, mandatory <version>/<repository> coordinates, e.g. -d edge/main")
	assetsCleanupCmd.Flags().BoolVarP(&assets.CleanupDryRun, "dry-run", "n", false, "Only show what would be deleted, without deleting anything")
	assetsUploadCmd.Flags().BoolVarP(&assets.ReindexRepo, "reindex", "r", false, "Reindex repo after the upload")

	assetInfoCmd.Flags().BoolVarP(&assets.JsonOutput, "json", "j", false, "Output asset information as JSON")
	assetsComponentInfoCmd.Flags().BoolVarP(&assets.JsonOutput, "json", "j", false, "Output asset information as JSON")

	// Shell completion: repository and package names. Asset IDs and download URLs are opaque and
	// span every repository (no REPO_NAME argument narrows them down): get them from `assets ls`
	assetsCmd.ValidArgsFunction = noCompletion
	assetsListCmd.ValidArgsFunction = completeArgs(repositoryNames)
	assetInfoCmd.ValidArgsFunction = noCompletion
	assetsUploadCmd.ValidArgsFunction = completeArgs(repositoryNames, fileCompletion)
	assetsDownloadCmd.ValidArgsFunction = completeArgs(noCompletion, fileCompletion)
	assetsLatestCmd.ValidArgsFunction = completeArgs(repositoryNames, packageNames)
	assetsDeleteCmd.ValidArgsFunction = noCompletion
	assetsComponentInfoCmd.ValidArgsFunction = completeArgs(repositoryNames, packageNames)
	assetsCleanupCmd.ValidArgsFunction = completeVariadic(repositoryNames, packageNames)
	// -d is a directory inside the repository (or alpine coordinates), not a local one
	mustRegisterFlagCompletion(assetsUploadCmd, "directory", noCompletion)
}
