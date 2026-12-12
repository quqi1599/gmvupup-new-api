package middleware

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const securityEventKey = "security_audit_event"

var securityActions = map[string]string{
	"POST /api/user/login":                         "login.password",
	"POST /api/user/login/2fa":                     "login.2fa",
	"POST /api/user/passkey/login/finish":          "login.passkey",
	"GET /api/oauth/wechat":                        "login.wechat",
	"GET /api/oauth/telegram/login":                "login.telegram",
	"GET /api/oauth/:provider":                     "login.oauth",
	"GET /api/user/token":                          "user.access_token_issue",
	"POST /api/user/manage":                        "user.manage",
	"POST /api/channel/:id/key":                    "channel.key_view",
	"POST /api/token/":                             "token.create",
	"PUT /api/token/":                              "token.update",
	"DELETE /api/token/:id":                        "token.delete",
	"POST /api/token/batch":                        "token.delete_batch",
	"POST /api/token/:id/key":                      "token.key_view",
	"POST /api/token/batch/keys":                   "token.key_view_batch",
	"PUT /api/token/admin/":                        "token.admin.update",
	"DELETE /api/token/admin/:id":                  "token.admin.delete",
	"POST /api/token/admin/batch":                  "token.admin.delete_batch",
	"POST /api/token/admin/:id/key":                "token.admin.key_view",
	"POST /api/token/admin/batch/keys":             "token.admin.key_view_batch",
	"POST /api/token/admin/saas-topup/grant-quota": "token.admin.saas_grant",
	"POST /api/token/admin/grant-quota":            "token.admin.grant",
	"GET /api/log/token/export":                    "log.export",
	"POST /api/log/token/export-jobs":              "log.export_create",
	"GET /api/log/token/export-jobs/:id/download":  "log.download",
}

// The controller marks success only after its operation or session save.
// Status 200 alone is ambiguous. In particular we never buffer key responses.
func SecurityOperation(c *gin.Context) *model.SecurityEvent {
	if v, ok := c.Get(securityEventKey); ok {
		return v.(*model.SecurityEvent)
	}
	return &model.SecurityEvent{}
}

func SecurityAudit() gin.HandlerFunc {
	proxies, err := parseLoginProxies(os.Getenv("LOGIN_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		panic(err)
	}
	return newSecurityAudit(proxies, &securityRejections{write: common.SysLog})
}

func newSecurityAudit(proxies loginProxies, rejections *securityRejections) gin.HandlerFunc {
	return func(c *gin.Context) {
		action, ok := securityActions[c.Request.Method+" "+c.FullPath()]
		if !ok {
			c.Next()
			return
		}
		ip, _ := proxies.source(c.Request)
		event := &model.SecurityEvent{
			Action: action, Source: common.GenerateHMAC("security-audit-ip:" + ip)[:20],
			AttemptID: c.GetString(common.AttemptIdKey),
		}
		if id, err := strconv.Atoi(c.Param("id")); err == nil && id > 0 && action != "channel.key_view" && action != "log.download" {
			event.TokenID = id
		}
		if action == "channel.key_view" {
			if id, err := strconv.Atoi(c.Param("id")); err == nil && id > 0 {
				event.ChannelID = id
			}
		}
		c.Set(securityEventKey, event)
		c.Next()
		if event.Skip {
			return
		}
		event.HTTPStatus = c.Writer.Status()
		if event.ActorID == 0 && c.GetInt("id") > 0 {
			event.ActorID = c.GetInt("id")
			event.ActorRole = c.GetInt("role")
			switch {
			case c.GetBool("use_access_token"):
				event.AuthMethod = "access_token"
			case c.GetInt("token_id") > 0:
				event.AuthMethod = "api_key"
				event.TokenID, event.TargetID = c.GetInt("token_id"), event.ActorID
			default:
				event.AuthMethod = "session"
			}
		}
		if !event.Success && (event.HTTPStatus == http.StatusTooManyRequests ||
			(event.ActorID == 0 && event.JobRef == "")) {
			rejections.add(event)
			return
		}
		model.RecordSecurityEvent(*event)
	}
}

// Public failures never open a database connection. Summaries go to the
// application log once per minute, bounded even for rotating source addresses.
type securityRejections struct {
	sync.Mutex
	counts map[string]int
	write  func(string)
}

func (b *securityRejections) add(event *model.SecurityEvent) {
	b.Lock()
	defer b.Unlock()
	if b.counts == nil {
		b.counts = make(map[string]int)
		time.AfterFunc(time.Minute, b.flush)
	}
	key := fmt.Sprintf("%s http=%d source=%s", event.Action, event.HTTPStatus, event.Source)
	if _, ok := b.counts[key]; !ok && len(b.counts) >= 256 {
		key = fmt.Sprintf("%s http=%d source=other", event.Action, event.HTTPStatus)
	}
	b.counts[key]++
}

func (b *securityRejections) flush() {
	b.Lock()
	counts := b.counts
	b.counts = nil
	b.Unlock()
	for key, count := range counts {
		b.write(fmt.Sprintf("security_rejections window_seconds=60 action=%s count=%d", key, count))
	}
}
