package service

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/service/testutil"
)

func TestMCPServiceUsesVolatileTokenWhenKeychainReadFails(t *testing.T) {
	db := testutil.NewTestDB(t)
	keychain := newMCPTestKeychain()
	keychain.getErr = errors.New("keychain is not activatable")
	service := NewMCPService(db, keychain, nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)

	require.NoError(t, service.Initialize())
	status, err := service.GetStatus()
	require.NoError(t, err)
	require.NotEmpty(t, status.Token)
	assert.True(t, service.secrets.isVolatile(mcpTokenAccount))

	keychain.getErr = nil
	again, err := service.GetStatus()
	require.NoError(t, err)
	assert.Equal(t, status.Token, again.Token)
}

func TestMCPServiceStatusToleratesUnavailableTokenRead(t *testing.T) {
	db := testutil.NewTestDB(t)
	keychain := newMCPTestKeychain()
	service := NewMCPService(db, keychain, nil, nil, newMockEventBus(), testutil.NewTestLogger())
	_, err := service.ensureInitialSettings()
	require.NoError(t, err)
	keychain.getErr = errors.New("keychain is not activatable")

	status, err := service.status()
	require.NoError(t, err)
	assert.Empty(t, status.Token)
}
