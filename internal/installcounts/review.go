package installcounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
)

// ReviewFailure never reads the install queue. Sending this single summary
// requires separate approval of the exact body, regardless of install sharing.
func ReviewFailure(ctx context.Context, product, reason string, approve func(string) bool) (bool, error) {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" || approve == nil || !Failure(product, reason) {
		return false, errors.New("unsupported failure summary")
	}
	var random [16]byte
	rand.Read(random[:])
	body, err := json.Marshal(report{Item: "failures/" + product + "/" + reason, Event: hex.EncodeToString(random[:])})
	if err != nil || !approve(string(body)) {
		return false, err
	}
	resp, err := request(ctx, http.MethodPost, body)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return false, errors.New("report not accepted")
	}
	return true, nil
}
