// nxtools
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original timestamp: 2026/03/05 22:59
// Original filename: src/blobstores/remove.go

package blobstores

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"nxtools/rest"
	"nxtools/shared"

	cerr "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v6/terminalfx"
)

// RemoveBlob deletes a blob store. A non-empty blob store is refused unless
// ForceRemove is set: Nexus itself can leave blobs behind after the last
// repository using the store is deleted (soft-deleted blobs, metadata), so
// "non-empty" does not always mean "still in use". The force flag only skips
// our own check; Nexus still refuses to delete a store that a repository or
// a group blob store references, and that refusal is reported as-is.
func RemoveBlob(blobname string) *cerr.CustomError {
	var blobs []BlobStoreSummary
	var e1 *cerr.CustomError

	c, err := rest.NewClientFromEnvFile(shared.Envfile)
	if err != nil {
		return err
	}

	if blobs, e1 = ListBlobs(false); e1 != nil {
		return e1
	}

	var target *BlobStoreSummary
	for i := range blobs {
		if blobs[i].Name == blobname {
			target = &blobs[i]
			break
		}
	}
	if target == nil {
		return &cerr.CustomError{Title: "Remove blob " + blobname + " failed", Message: "No such blob store"}
	}

	if target.BlobCount > 0 {
		if !ForceRemove {
			return &cerr.CustomError{Title: "Remove blob " + blobname + " failed",
				Message: fmt.Sprintf("Blob non-empty (still contains %d assets); use --force to remove it anyway", target.BlobCount)}
		}
		if !shared.QuietOutput {
			fmt.Println(hftx.WarningSign(fmt.Sprintf("Forcing removal of blob %s (still contains %d assets)", blobname, target.BlobCount)))
		}
	}

	resp, e2 := c.Do(context.Background(), http.MethodDelete, "/service/rest/v1/blobstores/"+blobname, nil, nil, nil)
	if e2 != nil {
		return e2
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		msg := "HTTP status code: " + resp.Status
		if body, _ := io.ReadAll(resp.Body); len(strings.TrimSpace(string(body))) > 0 {
			msg += ": " + strings.TrimSpace(string(body))
		}
		return &cerr.CustomError{Title: "Unable to delete blob " + blobname, Message: msg}
	}

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign("Successfully deleted blob " + blobname))
	}
	return nil
}
