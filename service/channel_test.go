package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
)

func TestShouldDisableChannelSeparatesNoReplayFromNoPenalty(t *testing.T) {
	oldEnabled := common.AutomaticDisableChannelEnabled
	oldRanges := operation_setting.AutomaticDisableStatusCodeRanges
	common.AutomaticDisableChannelEnabled = true
	operation_setting.AutomaticDisableStatusCodeRanges = []operation_setting.StatusCodeRange{{
		Start: http.StatusInternalServerError,
		End:   http.StatusInternalServerError,
	}}
	t.Cleanup(func() {
		common.AutomaticDisableChannelEnabled = oldEnabled
		operation_setting.AutomaticDisableStatusCodeRanges = oldRanges
	})

	localCancellation := types.NewErrorWithStatusCode(
		errors.New("client canceled"),
		types.ErrorCodeDoRequestFailed,
		http.StatusInternalServerError,
		types.ErrOptionWithSkipRetry(),
	)
	require.False(t, ShouldDisableChannel(localCancellation))

	postWriteUpstreamFailure := types.NewErrorWithStatusCode(
		errors.New("upstream response header timeout"),
		types.ErrorCodeDoRequestFailed,
		http.StatusInternalServerError,
		types.ErrOptionWithSkipRetry(),
		types.ErrOptionWithChannelPenalty(),
	)
	require.True(t, ShouldDisableChannel(postWriteUpstreamFailure))
}

func TestRequestErrorsDoNotAffectChannelHealth(t *testing.T) {
	old, ranges := common.AutomaticDisableChannelEnabled, operation_setting.AutomaticDisableStatusCodeRanges
	t.Cleanup(func() {
		common.AutomaticDisableChannelEnabled = old
		operation_setting.AutomaticDisableStatusCodeRanges = ranges
	})
	common.AutomaticDisableChannelEnabled = true
	operation_setting.AutomaticDisableStatusCodeRanges = []operation_setting.StatusCodeRange{{Start: 401, End: 599}}
	upstream := types.NewOpenAIError(errors.New("upstream"), types.ErrorCodeBadResponseStatusCode, 401)
	for _, tc := range []struct {
		err  *types.NewAPIError
		want bool
	}{
		{types.NewErrorWithStatusCode(errors.New("conversion"), types.ErrorCodeConvertRequestFailed, 401), false},
		{types.NewError(errors.New("local"), types.ErrorCodeReadRequestBodyFailed), false},
		{types.NewError(errors.New("bad config"), types.ErrorCodeChannelInvalidKey), true},
		{types.NewErrorWithStatusCode(upstream, types.ErrorCodeInvalidRequest, 401), true},
		{types.NewErrorWithStatusCode(errors.New("upstream"), types.ErrorCodeInvalidRequest, 503, types.ErrOptionWithUpstreamResponse()), true},
	} {
		require.Equal(t, tc.want, ShouldDisableChannel(tc.err), tc.err)
		require.Equal(t, tc.want, ShouldCountChannelCircuitFailure(tc.err), tc.err)
	}
}
