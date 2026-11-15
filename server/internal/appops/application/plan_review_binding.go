package application

import (
	"crypto/sha256"
	"encoding/hex"
)

func fixedReviewDigest(review string) string {
	sum := sha256.Sum256([]byte(review))
	return hex.EncodeToString(sum[:])
}
