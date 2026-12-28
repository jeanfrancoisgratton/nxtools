// nxtools
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original timestamp: 2026/03/05 20:06
// Original filename: src/cmd/blobstores_commands.go

package cmd

import (
	"fmt"
	"os"

	"nxtools/blobstores"
	"nxtools/tasks"

	"github.com/spf13/cobra"
)

var blobCmd = &cobra.Command{
	Use:     "blob",
	Aliases: []string{"blobs", "blobstore", "blobstores"},
	Example: "nxtools blob list\n" +
		"  nxtools blob add --type file myBlobStore\n" +
		"  nxtools blob compact myBlobStore\n" +
		"  nxtools blob rm myBlobStore",
	Short: "Blobstore-related sub-command",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Valid subcommands are: { list | create | delete | compact }")
	},
}

var blobListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Example: "nxtools blob list FLAGS",
	Short:   "Lists all blobs visible to the configured user",
	Run: func(cmd *cobra.Command, args []string) {
		if _, err := blobstores.ListBlobs(true); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var blobRemoveCmd = &cobra.Command{
	Use:     "remove",
	Aliases: []string{"rm", "delete", "del"},
	Example: "nxtools blob rm FLAGS blobstore\n" +
		"  nxtools blob rm --force alpineStore",
	Args:  cobra.ExactArgs(1),
	Short: "Removes a blobstore from the server",
	Long: "Removes a blobstore from the server. A non-empty blobstore is refused unless --force is given;\n" +
		"Nexus can leave blobs behind after the last repository using a store is deleted.\n" +
		"Nexus still refuses to remove a blobstore that a repository or blobstore group uses.",
	Run: func(cmd *cobra.Command, args []string) {
		if err := blobstores.RemoveBlob(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var blobAddCmd = &cobra.Command{
	Use:     "add",
	Aliases: []string{"create"},
	Example: "nxtools blob add FLAGS blobstore",
	Args:    cobra.ExactArgs(1),
	Short:   "Creates a blobstore from the server",
	Run: func(cmd *cobra.Command, args []string) {
		if blobstores.SoftQuotaEnabled {
			blobstores.SoftQuotaSummary = blobstores.SoftQuotaStruct{Type: blobstores.SoftQuotaType, Limit: blobstores.SoftQuotaLimit}
		}
		if err := blobstores.CreateBlob(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var blobCompactCmd = &cobra.Command{
	Use:     "compact BLOBSTORE_NAME",
	Example: "nxtools blob compact [-e defaultEnv.json] pypiLocal",
	Args:    cobra.ExactArgs(1),
	Short:   "Runs the pre-existing compact task for a blob store",
	Run: func(cmd *cobra.Command, args []string) {
		if err := tasks.CompactBlobStore(args[0]); err != nil {
			fmt.Println(err.Error())
			os.Exit(1)
		}
	},
}

func init() {
	blobCmd.AddCommand(blobListCmd, blobRemoveCmd, blobAddCmd, blobCompactCmd)

	blobRemoveCmd.Flags().BoolVarP(&blobstores.ForceRemove, "force", "f", false, "Remove the blobstore even if it still contains assets")

	blobAddCmd.Flags().StringVar(&blobstores.Blobtype, "type", "file", "Blob type (file, gcp, amazon, azure, group)")
	blobAddCmd.Flags().StringVar(&blobstores.FileBlobPath, "path", "", "File blob path")
	blobAddCmd.Flags().BoolVarP(&blobstores.SoftQuotaEnabled, "softquota", "s", false, "Soft quota enabled or not")
	blobAddCmd.Flags().StringVar(&blobstores.SoftQuotaType, "sqtype", "spaceUsedQuota", "Softquota type, 'spaceRemainingQuota' or 'spaceUsedQuota'")
	blobAddCmd.Flags().Int64Var(&blobstores.SoftQuotaLimit, "sqlimit", 0, "Soft quota limit")
	_ = blobAddCmd.MarkFlagRequired("type")

	// Shell completion
	blobCmd.ValidArgsFunction = noCompletion
	blobListCmd.ValidArgsFunction = noCompletion
	blobRemoveCmd.ValidArgsFunction = completeArgs(blobstoreNames)
	blobAddCmd.ValidArgsFunction = noCompletion
	blobCompactCmd.ValidArgsFunction = completeArgs(blobstoreNames)
	// Only file blob stores can be created so far (see blobstores.CreateBlob)
	mustRegisterFlagCompletion(blobAddCmd, "type", fixedValues("file"))
	mustRegisterFlagCompletion(blobAddCmd, "sqtype", fixedValues("spaceUsedQuota", "spaceRemainingQuota"))
	// --path is a path on the Nexus server, not a local one
	mustRegisterFlagCompletion(blobAddCmd, "path", noCompletion)
}
