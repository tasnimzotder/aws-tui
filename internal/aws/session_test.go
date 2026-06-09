package aws

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// At scale the TUI fans out across many services and auto-refreshes, so the
// session must use adaptive retry (client-side rate limiting) to avoid being
// throttled into exponential backoff.
func TestNewSession_UsesAdaptiveRetry(t *testing.T) {
	s, err := NewSession(context.Background(), "us-east-1", "")
	require.NoError(t, err)
	assert.Equal(t, aws.RetryModeAdaptive, s.Config.RetryMode)
	assert.Equal(t, 10, s.Config.RetryMaxAttempts)
}
