package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSecurityAuditRejectionsBoundedWithoutDroppingCounts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		summaries := make(chan string, 1010)
		batch := securityRejections{write: func(s string) { summaries <- s }}
		for i := range 1000 {
			batch.add(&model.SecurityEvent{Action: "login.password", HTTPStatus: 429, Source: fmt.Sprint(i)})
		}
		for range 10 {
			batch.add(&model.SecurityEvent{Action: "login.password", HTTPStatus: 200, Source: "same"})
		}
		require.Empty(t, summaries)
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		require.Len(t, summaries, 258)
		counts := map[string]int{}
		close(summaries)
		for line := range summaries {
			require.Contains(t, line, "action=login.password")
			suffix := strings.Split(line, " count=")
			require.Len(t, suffix, 2)
			n, err := strconv.Atoi(suffix[1])
			require.NoError(t, err)
			status := strings.Split(strings.Split(line, "http=")[1], " ")[0]
			counts[status] += n
		}
		require.Equal(t, map[string]int{"429": 1000, "200": 10}, counts)
		require.Nil(t, batch.counts)
	})
}

func TestSecurityAuditRejectsAreAggregatedBeforeControllers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		summaries := make(chan string, 3)
		b := &securityRejections{write: func(line string) { summaries <- line }}
		engine := gin.New()
		engine.Use(newSecurityAudit(nil, b))
		engine.POST("/api/user/login", func(c *gin.Context) {
			if c.GetHeader("Limited") != "" {
				c.AbortWithStatus(http.StatusTooManyRequests)
				return
			}
			c.JSON(http.StatusOK, gin.H{"success": false})
		})
		for _, limited := range []string{"", "yes", "yes"} {
			r := httptest.NewRequest(http.MethodPost, "/api/user/login?credential=private-sentinel", nil)
			r.Header.Set("Limited", limited)
			r.RemoteAddr = "203.0.113.5:32005"
			engine.ServeHTTP(httptest.NewRecorder(), r)
		}
		require.Empty(t, summaries)
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		require.Len(t, summaries, 2)
		close(summaries)
		for line := range summaries {
			require.NotContains(t, line, "private-sentinel")
			require.NotContains(t, line, "203.0.113.5")
			if strings.Contains(line, "http=429") {
				require.Contains(t, line, "count=2")
			} else {
				require.Contains(t, line, "http=200")
				require.Contains(t, line, "count=1")
			}
		}
	})
}
