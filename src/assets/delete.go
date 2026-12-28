// nxtools
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original timestamp: 2026/03/13 22:01
// Original filename: src/assets/delete.go

package assets

import (
	"context"
	"fmt"
	"net/http"

	"nxtools/rest"
	"nxtools/shared"

	cerr "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v6/terminalfx"
)

func DeleteAssets(assets []string) *cerr.CustomError {
	c, err := rest.NewClientFromEnvFile(shared.Envfile)
	if err != nil {
		return err
	}

	for _, asset := range assets {
		if e2 := deleteAssetByID(c, asset); e2 != nil {
			return e2
		}
		if !shared.QuietOutput {
			fmt.Println(hftx.EnabledSign("Deleted " + asset))
		}
	}
	return nil
}

// deleteAssetByID deletes a single asset through DELETE /service/rest/v1/assets/{id}.
func deleteAssetByID(c *rest.Client, id string) *cerr.CustomError {
	resp, err := c.Do(context.Background(), http.MethodDelete, "/service/rest/v1/assets/"+id, nil, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return &cerr.CustomError{Title: "Unable to delete asset " + id, Message: "HTTP status code: " + resp.Status}
	}
	return nil
}
