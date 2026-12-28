package blobstores

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"nxtools/rest"
	"nxtools/shared"

	cerr "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v6/terminalfx"
)

// This is where we create blob stores
// As of v3.8x, the following blob stores are available: google (gcp), s3 (aws), azure, file, group
// nxtools will eventually support all of them, but for now we only support the file blob type

func CreateBlob(blobname string) *cerr.CustomError {
	bft := strings.TrimSpace(strings.ToLower(Blobtype))
	switch bft {
	case "file":
		return CreateFileBlob(blobname)
	default:
		return &cerr.CustomError{
			Title:   "Invalid Blobtype",
			Message: bft + " is not a supported blob type",
		}
	}
}

// Create a file-based blob store
// ENDPOINT = /service/rest/v1/blobstores/file

func CreateFileBlob(blobname string) *cerr.CustomError {
	var sq *SoftQuotaStruct
	if SoftQuotaEnabled {
		sq = &SoftQuotaStruct{
			Type:  SoftQuotaType,
			Limit: SoftQuotaLimit,
		}
	}

	if FileBlobPath == "" {
		FileBlobPath = blobname
	}

	fcr := FileCreateRequest{
		Name:      blobname,
		Path:      FileBlobPath,
		SoftQuota: sq,
	}

	payload, err := json.Marshal(fcr)
	if err != nil {
		return &cerr.CustomError{
			Title:   "Unable to build JSON payload",
			Message: err.Error(),
		}
	}

	c, e0 := rest.NewClientFromEnvFile(shared.Envfile)
	if e0 != nil {
		return e0
	}

	headers := http.Header{}
	headers.Set("Accept", "application/json")
	headers.Set("Content-Type", "application/json")

	resp, e2 := c.Do(context.Background(), http.MethodPost, "/service/rest/v1/blobstores/file", nil, bytes.NewReader(payload), headers)
	if e2 != nil {
		return e2
	}
	defer resp.Body.Close()

	if resp.StatusCode != 204 {
		body, _ := io.ReadAll(resp.Body)
		return &cerr.CustomError{
			Title:   "Unable to create blob store " + blobname,
			Message: fmt.Sprintf("HTTP %s: %s", resp.Status, string(body)),
		}
	}

	fmt.Println(hftx.EnabledSign("File-based blob store " + hftx.Green(blobname) + " with path " + hftx.Green(FileBlobPath) + " has been created"))
	return nil
}
