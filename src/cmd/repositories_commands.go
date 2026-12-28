// nxtools
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original timestamp: 2026/03/03
// Original filename: src/cmd/repositories_commands.go

package cmd

import (
	"fmt"
	"nxtools/assets"
	"nxtools/migrate"
	"os"

	"nxtools/repositories"

	hftx "github.com/jeanfrancoisgratton/helperFunctions/v6/terminalfx"
	"github.com/spf13/cobra"
)

var repoCmd = &cobra.Command{
	Use:     "repo",
	Aliases: []string{"repos", "repositories"},
	Example: "nxtools repo list\n" +
		"  nxtools repo create --format apt myAptRepo myBlobStore\n" +
		"  nxtools repo type myAptRepo\n" +
		"  nxtools repo supported\n" +
		"  nxtools repo migrate oldRepo newRepo\n" +
		"  nxtools repo delete myAptRepo",
	Short: "Repository-related sub-command",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Valid subcommands are: { list | create | delete | type | supported | migrate }")
	},
}

var repoListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Example: "nxtools repo list [-e defaultEnv.json] [--json]",
	Short:   "Lists all repositories visible to the configured user",
	Run: func(cmd *cobra.Command, args []string) {
		if _, err := repositories.ListRepositories(true); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var repoCreateCmd = &cobra.Command{
	Use:     "create",
	Aliases: []string{"add"},
	Example: "nxtools repo create [-e defaultEnv.json] --format FORMAT REPO_NAME BLOBSTORE_NAME",
	Short:   "Creates a repository (payload is recipe-specific)",
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		// some sanity checks before going ahead
		normalizedPolicy, ce := repositories.NormalizeWritePolicy(repositories.StorageWritePolicy)
		if ce != nil {
			fmt.Println(ce.Error())
			os.Exit(1)
		}
		repositories.StorageWritePolicy = normalizedPolicy

		// Alpine hosted repos are handled by an entirely separate path: Nexus
		// re-labels whatever signing key it's given under its own internal
		// identifier, so there's no point accepting a caller-supplied keyfile
		// (-k) here — it would look accepted but would never actually be the
		// key apk-tools ends up trusting. --sign generates a fresh keypair,
		// registers it, learns Nexus's identifier for it, and saves both
		// halves locally under that name.
		if repositories.IsAlpineFormat(repositories.RepoFormat) {
			warning, ce := repositories.CheckAlpineSigningRequirement(repositories.RepoSigningFile, cmd.Flags().Changed("sign"))
			if warning != "" {
				fmt.Println(hftx.WarningSign(warning))
			}
			if ce != nil {
				fmt.Println(ce.Error())
				os.Exit(1)
			}
			if err := assets.CreateSignedAlpineRepo(args[0], args[1], repositories.RepoSignKeyDir); err != nil {
				fmt.Println(err.Error())
			}
			return
		}

		// APT accepts either a caller-supplied key (-k/--keyfile, an existing PGP private key
		// Nexus is handed as-is — unlike Alpine, it's not relabeled) or --sign to have nxtools
		// generate one. Exactly one of the two is required.
		if repositories.IsAptFormat(repositories.RepoFormat) {
			mode, ce := repositories.CheckAptSigningRequirement(repositories.RepoSigningFile, cmd.Flags().Changed("sign"))
			if ce != nil {
				fmt.Println(ce.Error())
				os.Exit(1)
			}
			if mode == repositories.AptSignGenerate {
				if err := assets.CreateSignedAptRepo(args[0], args[1], repositories.RepoAptDistro, repositories.RepoSignKeyDir); err != nil {
					fmt.Println(err.Error())
				}
				return
			}
		}

		// ok, let's go
		if err := repositories.CreateRepository(args[0], args[1]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var repoDeleteCmd = &cobra.Command{
	Use:     "delete REPO_NAME",
	Aliases: []string{"rm", "remove"},
	Example: "nxtools repo delete [-e defaultEnv.json] my-repo-name",
	Short:   "Deletes a repository by name",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := repositories.DeleteRepository(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var repoQueryTypeCmd = &cobra.Command{
	Use:     "type",
	Example: "nxtools repo type [-e defaultEnv.json] REPO_NAME",
	Short:   "Returns the type of the repository",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if repoformat, err := repositories.QueryRepoType(args[0]); err != nil {
			fmt.Println(err.Error())
		} else {
			fmt.Println("Repository format: " + hftx.Blue(repoformat))
		}
	},
}

// repoReindexCmd is retired: reindexing is no longer exposed as a command. The underlying
// implementation still lives in tasks.ReindexRepo if this needs to come back.
// var repoReindexCmd = &cobra.Command{
// 	Use:     "reindex",
// 	Example: "nxtools repo reindex [-e defaultEnv.json] REPO_NAME",
// 	Short:   "Rebuilds the repository metadata",
// 	Args:    cobra.ExactArgs(1),
// 	Run: func(cmd *cobra.Command, args []string) {
// 		if err := tasks.ReindexRepo(args[0]); err != nil {
// 			fmt.Println(err.Error())
// 		}
// 	},
// }

var repoListSupportedCmd = &cobra.Command{
	Use:     "supported",
	Example: "nxtools repo supported [-e defaultEnv.json]",
	Short:   "Lists all repositories formats, by type, and show their support status",
	Run: func(cmd *cobra.Command, args []string) {
		repositories.ListSupportedFormats()
	},
}

var repoMigrateCmd = &cobra.Command{
	Use: "migrate",
	Example: "nxtools repo migrate OLD_REPO NEW_REPO [-e defaultEnv.json] [-k] [-l]\n" +
		"  nxtools repo migrate --sign[=PATH] OLD_ALPINE_REPO NEW_ALPINE_REPO\n" +
		"  nxtools repo migrate --sign[=PATH] OLD_APT_REPO NEW_APT_REPO\n" +
		"  nxtools repo migrate --keyfile PATH [--passphrase PASS] OLD_APT_REPO NEW_APT_REPO",
	Short: "Migrate OLD_REPO's contents to NEW_REPO",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if err := migrate.MigrateRepo(args[0], args[1]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

func init() {
	repoCmd.AddCommand(repoListCmd, repoCreateCmd, repoDeleteCmd, repoQueryTypeCmd, repoListSupportedCmd, repoMigrateCmd)

	repoListCmd.Flags().BoolVar(&repositories.RepoListJSONOutput, "json", false, "Output repository information as JSON")
	repoMigrateCmd.Flags().BoolVarP(&repositories.KeepSource, "keep", "k", false, "Keep source repository assets")
	// Reuses the same flag var as `assets list --latest`, rather than
	// introducing a second "latest-only" switch: migrateAssets feeds it straight into
	// assets.ListAssets, the exact mechanism those commands already use to resolve the
	// latest version of a package.
	repoMigrateCmd.Flags().BoolVarP(&assets.LatestAssetsOnly, "latest", "l", false, "Only migrate the latest version of each package")
	// -k is already taken by --keep on this command, so the signing flags below don't reuse
	// repoCreateCmd's shorthands. Only needed when the target repo doesn't exist yet and its
	// format requires a signing key (Alpine, APT) — see the format switch in migrate.go.
	repoMigrateCmd.Flags().StringVar(&repositories.RepoSigningFile, "keyfile", "", "APT only: existing private key location, required if the target repo does not exist yet and --sign wasn't given")
	repoMigrateCmd.Flags().StringVarP(&repositories.RepoSigningPassphrase, "passphrase", "p", "", "APT only: private key passphrase")
	repoMigrateCmd.Flags().StringVar(&repositories.RepoSignKeyDir, "sign", "",
		"Alpine/APT only: generate a signing keypair, register it with Nexus, and save both halves locally (optionally --sign=PATH to choose the save directory, default is the current directory); required if the target repo does not exist yet and (APT only) --keyfile wasn't given")
	repoMigrateCmd.Flags().Lookup("sign").NoOptDefVal = "."
	repoCreateCmd.Flags().StringVarP(&repositories.RepoFormat, "format", "f", "", "Repository format/recipe family (e.g. yum, apt, maven, docker)")
	repoCreateCmd.Flags().StringVarP(&repositories.RepoType, "type", "t", "hosted", "Repository type (hosted, proxy, group)")
	repoCreateCmd.Flags().StringVarP(&repositories.RepoSigningFile, "keyfile", "k", "", "Private key location")
	repoCreateCmd.Flags().StringVarP(&repositories.RepoSigningPassphrase, "passphrase", "p", "", "Private key passphrase")
	repoCreateCmd.Flags().StringVarP(&repositories.RepoAptDistro, "distro", "d", "nexus", "Debian-like distribution")
	repoCreateCmd.Flags().StringVarP(&repositories.StorageWritePolicy, "writepolicy", "w", "ALLOW", "Blob storage policy: ALLOW, ALLOW_ONCE, DENY")
	repoCreateCmd.Flags().BoolVarP(&repositories.StorageStrictContentValidation, "strict", "s", true, "Set this to disable strict content validation")
	repoCreateCmd.Flags().StringVarP(&repositories.MavenVersionPolicy, "versionpolicy", "v", "RELEASE", "Maven version policy")
	repoCreateCmd.Flags().StringVarP(&repositories.MavenLayoutPolicy, "layoutpolicy", "l", "STRICT", "Maven layout policy")
	repoCreateCmd.Flags().StringVarP(&repositories.RepoContentDisposition, "contentdisposition", "c", "INLINE", "Maven content disposition")
	repoCreateCmd.Flags().UintVarP(&repositories.YumRepodataDepth, "repodepth", "r", 0, "Yum repository data depth")
	repoCreateCmd.Flags().StringVarP(&repositories.YumDeployPolicy, "deploypolicy", "D", "PERMISSIVE", "Maven content disposition")
	repoCreateCmd.Flags().BoolVarP(&repositories.DockerV1Enabled, "v1api", "1", false, "Allow v1 API calls")
	repoCreateCmd.Flags().BoolVarP(&repositories.DockerForceBasicAuth, "basic", "b", false, "Allow basic http(s) auth")
	repoCreateCmd.Flags().UintVar(&repositories.DockerHttpPort, "http", 0, "HTTPS port the registry listens on")
	repoCreateCmd.Flags().UintVar(&repositories.DockerHttpsPort, "https", 0, "HTTP port the registry listens on")
	repoCreateCmd.Flags().StringVarP(&repositories.DockerSubdomain, "subdomain", "S", "", "Subdomain to route registry to")
	repoCreateCmd.Flags().BoolVarP(&repositories.DockerPathEnabled, "path", "P", false, "Path enabled")
	// Alpine and APT only. No shorthand: -S is already taken by --subdomain on
	// this same command. Bare --sign saves the generated keypair in the
	// current directory; --sign=PATH (note the required "=" — see
	// NoOptDefVal below) saves it under PATH instead, creating it if absent.
	repoCreateCmd.Flags().StringVar(&repositories.RepoSignKeyDir, "sign", "",
		"Alpine/APT only: generate a signing keypair, register it with Nexus, and save both halves locally (optionally --sign=PATH to choose the save directory, default is the current directory)")
	repoCreateCmd.Flags().Lookup("sign").NoOptDefVal = "."

	// Shell completion. migrate's NEW_REPO may not exist yet (migrate creates it), but offering the
	// existing repositories costs nothing when it does
	repoCmd.ValidArgsFunction = noCompletion
	repoListCmd.ValidArgsFunction = noCompletion
	repoCreateCmd.ValidArgsFunction = completeArgs(noCompletion, blobstoreNames)
	repoDeleteCmd.ValidArgsFunction = completeArgs(repositoryNames)
	repoQueryTypeCmd.ValidArgsFunction = completeArgs(repositoryNames)
	repoListSupportedCmd.ValidArgsFunction = noCompletion
	repoMigrateCmd.ValidArgsFunction = completeArgs(repositoryNames, repositoryNames)
	mustRegisterFlagCompletion(repoCreateCmd, "format", repoFormats)
	mustRegisterFlagCompletion(repoCreateCmd, "type", fixedValues("hosted", "proxy", "group"))
	mustRegisterFlagCompletion(repoCreateCmd, "writepolicy", fixedValues("ALLOW", "ALLOW_ONCE", "DENY"))
	mustRegisterFlagCompletion(repoCreateCmd, "versionpolicy", fixedValues("RELEASE", "SNAPSHOT", "MIXED"))
	mustRegisterFlagCompletion(repoCreateCmd, "layoutpolicy", fixedValues("STRICT", "PERMISSIVE"))
	mustRegisterFlagCompletion(repoCreateCmd, "contentdisposition", fixedValues("INLINE", "ATTACHMENT"))
	mustRegisterFlagCompletion(repoCreateCmd, "deploypolicy", fixedValues("STRICT", "PERMISSIVE"))
	mustRegisterFlagCompletion(repoCreateCmd, "keyfile", fileCompletion)
	mustRegisterFlagCompletion(repoCreateCmd, "sign", dirCompletion)
	mustRegisterFlagCompletion(repoMigrateCmd, "keyfile", fileCompletion)
	mustRegisterFlagCompletion(repoMigrateCmd, "sign", dirCompletion)

	// Mark "a" and "b" as mutually exclusive
	repoCreateCmd.MarkFlagsMutuallyExclusive("http", "https")
	_ = repoCreateCmd.MarkFlagRequired("format")
}
