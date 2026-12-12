package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestNormalizeLoginRequiresUniqueMailbox(t *testing.T) {
	setupUserUpdateTestState(t)
	hash, err := common.Password2Hash("test-password")
	require.NoError(t, err)
	a := User{Username: "first", Email: "Person+Tag@example.com", Password: hash, AffCode: "auth-one"}
	require.NoError(t, DB.Create(&a).Error)
	u := User{Username: "PERSON+TAG@example.com", Password: "test-password"}
	require.NoError(t, u.ValidateAndFill())
	require.Equal(t, a.Id, u.Id)
	b := User{Username: "second", Email: "person+tag@example.com", Password: hash, AffCode: "auth-two"}
	require.NoError(t, DB.Create(&b).Error)
	login := User{Username: "person+tag@example.com", Password: "test-password"}
	require.ErrorIs(t, login.ValidateAndFill(), ErrInvalidCredentials)
	require.ErrorIs(t, (&User{Email: login.Email}).FillUserByEmail(), ErrEmailAmbiguous)
	require.NoError(t, (&User{Username: a.Username, Password: "test-password"}).ValidateAndFill())
}

func TestTwoFAFailureWindowAfterExpiry(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&TwoFA{}))
	for _, tt := range []struct {
		name           string
		offset         time.Duration
		failures, want int
		locked         bool
	}{
		{"restart", -time.Minute, 1, 1, false},
		{"lock again", -time.Minute, common.MaxFailAttempts, common.MaxFailAttempts, true},
		{"active", time.Minute, 1, common.MaxFailAttempts, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			until := time.Now().Add(tt.offset)
			row := TwoFA{UserId: 180, IsEnabled: true, Secret: "temporary", FailedAttempts: common.MaxFailAttempts, LockedUntil: &until}
			require.NoError(t, DB.Create(&row).Error)
			t.Cleanup(func() { DB.Unscoped().Delete(&row) })
			var original TwoFA
			require.NoError(t, DB.First(&original, row.Id).Error)
			for range tt.failures {
				require.NoError(t, (&TwoFA{Id: row.Id}).IncrementFailedAttempts())
			}
			var stored TwoFA
			require.NoError(t, DB.First(&stored, row.Id).Error)
			require.Equal(t, tt.want, stored.FailedAttempts)
			require.Equal(t, tt.locked, stored.IsLocked())
			if tt.offset > 0 {
				require.True(t, original.LockedUntil.Equal(*stored.LockedUntil))
			}
			if !tt.locked {
				require.Nil(t, stored.LockedUntil)
			}
		})
	}
}
