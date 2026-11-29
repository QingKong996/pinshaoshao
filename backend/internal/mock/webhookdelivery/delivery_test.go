package webhookdelivery

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateErrorKeepsValidUTF8(t *testing.T) {
	value := strings.Repeat("a", maxErrorMessageLength-1) +
		"汉" +
		strings.Repeat("b", 10)

	truncated := truncateError(value)

	if !utf8.ValidString(truncated) {
		t.Fatalf("truncated error is not valid UTF-8: %q", truncated)
	}
	if len(truncated) > maxErrorMessageLength {
		t.Fatalf("truncated length = %d, want <= %d", len(truncated), maxErrorMessageLength)
	}
}
