package controller

import (
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestCompletedSetupOnlyReportsStatus(t *testing.T) {
	old := constant.Setup
	constant.Setup = true
	t.Cleanup(func() { constant.Setup = old })
	out := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(out)
	GetSetup(ctx)
	require.JSONEq(t, `{"success":true,"data":{"status":true}}`, out.Body.String())
}
