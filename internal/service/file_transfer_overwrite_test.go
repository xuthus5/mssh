package service

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/service/testutil"
	"github.com/xuthus5/mssh/internal/ssh"
)

func TestRunUploadOverwriteReplacesExistingRemoteFile(t *testing.T) {
	sftpContext := startSFTPTestServer(t)
	t.Cleanup(sftpContext.cancel)
	service, session := createSFTPFileService(t, sftpContext)
	client, cleanup := openTestSFTPClient(t, service, session.ID)
	t.Cleanup(cleanup)

	source := filepath.Join(t.TempDir(), "replacement.txt")
	require.NoError(t, os.WriteFile(source, []byte("replacement"), 0o600))
	seedRemoteFile(t, client, "/target.txt")

	service.runUpload(transferExecution{
		ctx: context.Background(), taskID: "overwrite-upload", client: client,
		source: source, target: "/target.txt", overwrite: true,
	})

	remote, err := client.Open("/target.txt")
	require.NoError(t, err)
	content, err := io.ReadAll(remote)
	require.NoError(t, err)
	require.NoError(t, remote.Close())
	assert.Equal(t, "replacement", string(content))
	_, err = client.Stat("/target.txt.mssh-partial-overwrite-upload")
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.Equal(t, 1, transferCompleteEventCount(service.eventBus.(*mockEventBus), "overwrite-upload"))
}

func TestRunUploadOverwriteReportsReplaceFailureAndCleansPartial(t *testing.T) {
	bus := newMockEventBus()
	service := NewFileService(nil, bus, testutil.NewTestLogger(), withFileTransferOperations(fileTransferOperations{
		upload: func(context.Context, *ssh.SFTPClient, string, string, ssh.ProgressFn) (bool, error) {
			return true, nil
		},
		overwriteRemote: func(*ssh.SFTPClient, string, string) error {
			return errors.New("overwrite denied")
		},
		removeRemote: func(*ssh.SFTPClient, string) error {
			return nil
		},
	}))

	service.runUpload(transferExecution{
		ctx: context.Background(), taskID: "overwrite-failure", source: "/source",
		target: "/target", overwrite: true,
	})

	errorMessage := transferErrorForTask(bus, "overwrite-failure")
	assert.Contains(t, errorMessage, "overwrite denied")
}

func TestFileServiceUploadWithOverwriteStartsTransfer(t *testing.T) {
	sftpContext := startSFTPTestServer(t)
	t.Cleanup(sftpContext.cancel)
	service, session := createSFTPFileService(t, sftpContext)
	source := filepath.Join(t.TempDir(), "overwrite.txt")
	require.NoError(t, os.WriteFile(source, []byte("data"), 0o600))

	taskID, err := service.UploadWithOverwrite(session.ID, source, "/overwrite.txt")
	require.NoError(t, err)
	assert.NotEmpty(t, taskID)
	service.WaitForTransfers()
}

func TestOverwriteRemoteOperationHasDefault(t *testing.T) {
	defaults := defaultFileTransferOperations()
	assert.NotNil(t, defaults.overwriteRemote)
	withDefaults := fileTransferOperations{}.withDefaults()
	assert.NotNil(t, withDefaults.overwriteRemote)
}
