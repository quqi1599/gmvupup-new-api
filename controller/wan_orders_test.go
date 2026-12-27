package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Exercise the same isolated databases as the CNY compatibility workflow.
func TestWanOrderDatabaseCompatibility(t *testing.T) {
	dialects := []string{"sqlite"}
	for _, name := range []string{"mysql", "postgres"} {
		key := strings.ToUpper(name) + "_DSN"
		dsn := os.Getenv("TEST_TOPUP_" + key)
		if dsn == "" {
			dsn = os.Getenv("TEST_" + key)
		}
		if dsn != "" {
			t.Setenv("TEST_"+key, dsn)
			dialects = append(dialects, name)
		}
	}
	for _, name := range dialects {
		for _, upgrade := range []bool{false, true} {
			kind := "fresh"
			if upgrade {
				kind = "upgrade"
			}
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Setenv("TEST_TASK_DB_DIALECT", name)
				tables := []any{&model.Task{}}
				if !upgrade {
					tables = append(tables, &model.WanOrder{})
				}
				db, typ := openTaskDialectDatabase(t, tables...)
				if upgrade {
					t.Cleanup(func() { require.NoError(t, db.Migrator().DropTable(&model.WanOrder{})) })
				}
				priorDB, priorType := model.DB, common.MainDatabaseType()
				model.DB = db
				common.SetMainDatabaseType(typ)
				t.Cleanup(func() { model.DB = priorDB; common.SetMainDatabaseType(priorType) })
				legacy := model.Task{UserId: 1, TaskID: "task_legacy", Platform: "duoyuan_happywan", SubmitTime: 1234, Status: model.TaskStatusSuccess, Progress: "100%", PrivateData: model.TaskPrivateData{TokenId: 2, ResultURL: "https://private.example/secret"}, Properties: model.Properties{OriginModelName: "happywan", Input: "private-prompt"}}
				require.NoError(t, db.Create(&legacy).Error)
				require.NoError(t, db.AutoMigrate(&model.Task{}, &model.WanOrder{}))
				testWanReplay(t)
				require.NoError(t, db.AutoMigrate(&model.Task{}, &model.WanOrder{}))
				require.True(t, db.Migrator().HasIndex(&model.WanOrder{}, "TaskID"))
				x := model.NewWanOrder(1, 2, "key-123")
				existing, err := x.Existing(t.Context())
				require.NoError(t, err)
				require.NotNil(t, existing)
				_, won, err := x.Reserve(t.Context())
				require.NoError(t, err)
				assert.False(t, won)
				var count int64
				require.NoError(t, db.Model(&model.WanOrder{}).Count(&count).Error)
				assert.EqualValues(t, 2, count)
			})
		}
	}
}

func testWanReplay(t *testing.T) {
	const body = `{"model":"happywan","prompt":"A cup"}`
	makeContext := func(path, payload string, user, token int) (*gin.Context, *httptest.ResponseRecorder) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		method := http.MethodGet
		if payload != "" {
			method = http.MethodPost
		}
		c.Request = httptest.NewRequest(method, path, strings.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Request.Header.Set("Idempotency-Key", "key-123")
		c.Set("id", user)
		c.Set("token_id", token)
		t.Cleanup(func() { common.CleanupBodyStorage(c) })
		return c, rec
	}
	a, _ := makeContext("/api/wan/videos", body, 1, 2)
	b, wait := makeContext("/v1/videos", body, 1, 2)
	ctx, disconnect := context.WithCancel(t.Context())
	defer disconnect()
	a.Request = a.Request.WithContext(ctx)
	WanIdempotency(a)
	WanIdempotency(b)
	require.False(t, a.IsAborted())
	require.False(t, b.IsAborted())
	assert.Equal(t, "stop", decideTaskRetry(a, &dto.TaskError{StatusCode: 502}, 2).Action)
	order := a.MustGet(wanOrderContextKey).(*model.WanOrder)
	finish, ok := beginWanSubmission(a, order)
	require.True(t, ok)
	defer finish()
	disconnect()
	require.NoError(t, a.Request.Context().Err(), "accepted order outlives the caller")
	_, ok = beginWanSubmission(b, b.MustGet(wanOrderContextKey).(*model.WanOrder))
	require.False(t, ok)
	assert.Equal(t, http.StatusAccepted, wait.Code)
	assert.Contains(t, wait.Body.String(), `"status":"unknown"`)
	lookup, rec := makeContext("/v1/wan/tasks?idempotency_key=key-123", "", 1, 2)
	WanHistory(lookup)
	assert.Contains(t, rec.Body.String(), `"status":"unknown"`)

	// Persist the reserved ID as the normal asynchronous task insertion does.
	task := model.Task{UserId: 1, TaskID: order.TaskID, Platform: "duoyuan_happywan", Action: "reference_to_video", Quota: 123, SubmitTime: 1235, Status: model.TaskStatusInProgress, Progress: "80%", PrivateData: model.TaskPrivateData{TokenId: 2, UpstreamTaskID: "upstream-secret"}, Properties: model.Properties{OriginModelName: "happywan", Input: "private-prompt"}}
	require.NoError(t, task.InsertWithContext(a.Request.Context()))
	for _, item := range []struct {
		id          string
		user, token int
		name        string
	}{
		{"foreign-user", 3, 2, "happywan"}, {"sibling-token", 1, 3, "happywan"}, {"unrelated", 1, 2, "seedance"},
	} {
		require.NoError(t, model.DB.Create(&model.Task{TaskID: item.id, UserId: item.user, PrivateData: model.TaskPrivateData{TokenId: item.token}, Properties: model.Properties{OriginModelName: item.name}}).Error)
	}
	same, replay := makeContext("/v1/videos", body, 1, 2)
	WanIdempotency(same)
	require.True(t, same.IsAborted())
	assert.Equal(t, 200, replay.Code)
	assert.Contains(t, replay.Body.String(), order.TaskID)
	assert.NotContains(t, replay.Body.String(), "upstream-secret")
	for _, item := range []struct {
		payload string
		token   int
	}{{body, 3}, {strings.Replace(body, "cup", "bowl", 1), 2}} {
		c, w := makeContext("/v1/videos", item.payload, 1, item.token)
		WanIdempotency(c)
		assert.Equal(t, 409, w.Code)
		assert.NotContains(t, w.Body.String(), order.TaskID)
	}
	history := func(path string, user, token int) []wanTask {
		t.Helper()
		c, w := makeContext("/v1/wan/tasks"+path, "", user, token)
		WanHistory(c)
		require.Equal(t, 200, w.Code)
		assert.NotContains(t, w.Body.String(), "private-prompt")
		assert.NotContains(t, w.Body.String(), "secret")
		var out struct {
			Data []wanTask `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &out))
		return out.Data
	}
	rows := history("", 1, 2)
	require.Len(t, rows, 2)
	assert.Equal(t, order.TaskID, rows[0].ID)
	assert.Equal(t, 80, rows[0].Progress)
	assert.Equal(t, "key-123", rows[0].IdempotencyKey)
	assert.False(t, rows[0].Downloadable)
	assert.Equal(t, "task_legacy", rows[1].ID)
	assert.True(t, rows[1].Downloadable)
	assert.Equal(t, rows[1:], history("?page=2&page_size=1", 1, 2))
	assert.Equal(t, rows[:1], history("?idempotency_key=key-123", 1, 2))
	assert.Empty(t, history("?idempotency_key=key-123", 1, 3))
	assert.Empty(t, history("?idempotency_key=key-123", 3, 2))
	blocked, w := makeContext("/v1/wan/tasks", "", 1, 2)
	blocked.Set("token_model_limit_enabled", true)
	blocked.Set("token_model_limit", map[string]bool{"other": true})
	WanHistory(blocked)
	assert.Equal(t, 403, w.Code)
	other, _ := makeContext("/v1/videos", `{"model":"other"}`, 1, 2)
	WanIdempotency(other)
	assert.False(t, other.IsAborted())
	invalid, invalidRecorder := makeContext("/v1/videos", body, 1, 2)
	invalid.Request.Header.Add("Idempotency-Key", "second-claim")
	WanIdempotency(invalid)
	assert.Equal(t, http.StatusBadRequest, invalidRecorder.Code)
	rejected, _ := makeContext("/v1/videos", body, 1, 2)
	rejected.Request.Header.Set("Idempotency-Key", "declined")
	WanIdempotency(rejected)
	done, owner := beginWanSubmission(rejected, rejected.MustGet(wanOrderContextKey).(*model.WanOrder))
	require.True(t, owner)
	defer done()
	recordWanRejection(rejected, &dto.TaskError{StatusCode: 503, Code: "do_request_failed"})
	failed := history("?idempotency_key=declined", 1, 2)
	require.Len(t, failed, 1)
	assert.Equal(t, "unknown", failed[0].Status)
	recordWanRejection(rejected, &dto.TaskError{StatusCode: 403, Code: "insufficient_quota"})
	failed = history("?idempotency_key=declined", 1, 2)
	require.Len(t, failed, 1)
	assert.Equal(t, "failed", failed[0].Status)
	assert.Equal(t, 403, failed[0].RejectedStatus)
	duplicate, rejection := makeContext("/v1/videos", body, 1, 2)
	duplicate.Request.Header.Set("Idempotency-Key", "declined")
	WanIdempotency(duplicate)
	assert.Equal(t, 403, rejection.Code)
	assert.True(t, duplicate.IsAborted())
	_, exists := other.Get(wanOrderContextKey)
	assert.False(t, exists)
}

func TestWanContentDisposition(t *testing.T) {
	const attachment = `attachment; filename="happywan.mp4"`
	const upstream = `attachment; filename="source.mp4"`
	for _, tc := range []struct {
		name   string
		local  string
		remote []string
		want   []string
	}{
		{"wan overrides provider", attachment, []string{upstream}, []string{attachment}},
		{"wan without upstream name", attachment, nil, []string{attachment}},
		{"other video routes keep provider name", "", []string{upstream}, []string{upstream}},
		{"provider duplicates", "", []string{upstream, attachment}, []string{upstream}},
		{"neither specified", "", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst := make(http.Header)
			if tc.local != "" {
				dst.Set("Content-Disposition", tc.local)
			}
			src := http.Header{"Content-Disposition": tc.remote, "Content-Type": {"video/mp4"}}
			copyTaskMediaResponseHeaders(dst, src)
			require.Equal(t, tc.want, dst.Values("Content-Disposition"))
			require.Equal(t, "video/mp4", dst.Get("Content-Type"))
		})
	}
}
