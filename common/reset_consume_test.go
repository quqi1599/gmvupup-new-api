package common

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResetCodeConsumedOnce(t *testing.T) {
	const email = "reset-concurrent@example.com"
	RegisterVerificationCodeWithKey(email, "once", PasswordResetPurpose)
	t.Cleanup(func() { DeleteKey(email, PasswordResetPurpose) })
	require.False(t, ConsumeCodeWithKey(email, "wrong", PasswordResetPurpose))
	var count atomic.Int32
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			if ConsumeCodeWithKey(email, "once", PasswordResetPurpose) {
				count.Add(1)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, count.Load())
	require.False(t, VerifyCodeWithKey(email, "once", PasswordResetPurpose))
}
