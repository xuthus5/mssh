package ssh

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/ssh/testutil"
)

func startSFTPServer(t *testing.T) (string, func()) {
	t.Helper()
	return startSFTPServerWithHandlers(t, sftp.InMemHandler())
}

func connectSFTP(t *testing.T, addr string) (cw *ClientWrapper, client *sftp.Client) {
	t.Helper()
	cw = connectWrapper(t, addr)
	client, err := OpenSFTP(cw)
	require.NoError(t, err)
	return cw, client
}

func connectWrapper(t *testing.T, addr string) *ClientWrapper {
	t.Helper()
	s := model.Session{Host: "127.0.0.1", Port: mustParsePort(addr), Username: "test"}
	ctx := context.Background()
	cw, err := Connect(ctx, s, nil, testutil.KnownHostsPath(t), slog.Default())
	require.NoError(t, err)
	return cw
}

func TestOpenSFTP(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()
	assert.NotNil(t, client)
}

func TestOpenSFTP_ClosedWrapper(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	s := model.Session{Host: "127.0.0.1", Port: mustParsePort(addr), Username: "test"}
	ctx := context.Background()
	cw, err := Connect(ctx, s, nil, testutil.KnownHostsPath(t), slog.Default())
	require.NoError(t, err)
	cw.Close()
	_, err = OpenSFTP(cw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open sftp")
}

func TestOpenSFTP_NonSFTPServer(t *testing.T) {
	addr, cleanup := testutil.NewMockServer(t)
	defer cleanup()
	s := model.Session{Host: "127.0.0.1", Port: mustParsePort(addr), Username: "test"}
	ctx := context.Background()
	cw, err := Connect(ctx, s, nil, testutil.KnownHostsPath(t), slog.Default())
	require.NoError(t, err)
	defer cw.Close()
	_, err = OpenSFTP(cw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open sftp")
}

func TestListDir_EmptyRoot(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	entries, err := ListDir(client, "/")
	require.NoError(t, err)
	assert.NotNil(t, entries)
	assert.Empty(t, entries)
}

func TestListDir_NonExistentPath(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	_, err := ListDir(client, "/nonexistent")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "list dir")
}

func TestListDir_WithFiles(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	f, err := client.Create("/testfile.txt")
	require.NoError(t, err)
	_, _ = f.Write([]byte("hello"))
	_ = f.Close()

	_ = client.Mkdir("/testdir")

	entries, err := ListDir(client, "/")
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(entries), 2)

	var foundFile, foundDir bool
	for _, e := range entries {
		if e.Name == "testfile.txt" {
			foundFile = true
			assert.False(t, e.IsDir)
			assert.Equal(t, int64(5), e.Size)
			assert.Equal(t, "/testfile.txt", e.Path)
			assert.Equal(t, "-rw-r--r--", e.Permissions)
			assert.Equal(t, "65534:65534", e.Owner)
		}
		if e.Name == "testdir" {
			foundDir = true
			assert.True(t, e.IsDir)
			assert.Equal(t, "/testdir", e.Path)
			assert.Equal(t, "drwxr-xr-x", e.Permissions)
			assert.Equal(t, "65534:65534", e.Owner)
		}
	}
	assert.True(t, foundFile, "expected testfile.txt in listing")
	assert.True(t, foundDir, "expected testdir in listing")
}

func TestFileOwnerFallsBackWhenSysIsNotSFTPFileStat(t *testing.T) {
	localPath := filepath.Join(t.TempDir(), "local.txt")
	require.NoError(t, os.WriteFile(localPath, []byte("data"), 0o600))
	info, err := os.Stat(localPath)
	require.NoError(t, err)

	assert.Empty(t, fileOwner(info))
}

func TestListDir_Subdirectory(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	_ = client.Mkdir("/sub")
	f, err := client.Create("/sub/file.txt")
	require.NoError(t, err)
	_, _ = f.Write([]byte("data"))
	_ = f.Close()

	entries, err := ListDir(client, "/sub")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "file.txt", entries[0].Name)
	assert.Equal(t, "/sub/file.txt", entries[0].Path)
}

func TestRemotePathHelpersAlwaysUsePOSIXSeparators(t *testing.T) {
	assert.Equal(t, "/home/user/file.txt", remotePathJoin("/home/user", "file.txt"))
	assert.Equal(t, "/home/user", remotePathDir("/home/user/file.txt"))
	assert.NotContains(t, remotePathJoin("/home/user", "folder"), `\`)
}

func TestUploadFile_Success(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	tmpDir := t.TempDir()
	srcPath := filepath.Join(tmpDir, "test.txt")
	content := []byte("hello world test upload")
	err := os.WriteFile(srcPath, content, 0o600)
	require.NoError(t, err)

	err = UploadFile(client, srcPath, "/uploaded.txt", nil)
	require.NoError(t, err)

	info, err := client.Stat("/uploaded.txt")
	require.NoError(t, err)
	assert.Equal(t, int64(len(content)), info.Size())
}

func TestUploadFile_WithProgress(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	tmpDir := t.TempDir()
	srcPath := filepath.Join(tmpDir, "bigfile.bin")
	content := make([]byte, 100*1024)
	_, _ = rand.Read(content)
	err := os.WriteFile(srcPath, content, 0o600)
	require.NoError(t, err)

	var progressCalls []int64
	err = UploadFile(client, srcPath, "/bigfile.bin", func(transferred, total int64) {
		progressCalls = append(progressCalls, transferred)
	})
	require.NoError(t, err)
	require.NotEmpty(t, progressCalls)
	assert.Equal(t, int64(len(content)), progressCalls[len(progressCalls)-1])

	for i := 1; i < len(progressCalls); i++ {
		assert.Greater(t, progressCalls[i], progressCalls[i-1])
	}
}

func TestUploadFile_LocalFileNotFound(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := UploadFile(client, "/nonexistent/local/path", "/remote.txt", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open local")
}

func TestUploadFile_CreatesRemoteDirs(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	tmpDir := t.TempDir()
	srcPath := filepath.Join(tmpDir, "test.txt")
	err := os.WriteFile(srcPath, []byte("data"), 0o600)
	require.NoError(t, err)

	err = UploadFile(client, srcPath, "/a/b/c/d/file.txt", nil)
	require.NoError(t, err)

	info, err := client.Stat("/a/b/c/d/file.txt")
	require.NoError(t, err)
	assert.False(t, info.IsDir())
}

func TestDownloadFile_Success(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	content := []byte("download test content for verification")
	f, err := client.Create("/download-test.txt")
	require.NoError(t, err)
	_, err = f.Write(content)
	require.NoError(t, err)
	_ = f.Close()

	tmpDir := t.TempDir()
	dstPath := filepath.Join(tmpDir, "downloaded.txt")

	err = DownloadFile(client, "/download-test.txt", dstPath, nil)
	require.NoError(t, err)

	downloaded, err := os.ReadFile(dstPath)
	require.NoError(t, err)
	assert.Equal(t, content, downloaded)
}

func TestDownloadFile_WithProgress(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	content := make([]byte, 100*1024)
	_, _ = rand.Read(content)
	f, err := client.Create("/download-big.bin")
	require.NoError(t, err)
	_, err = f.Write(content)
	require.NoError(t, err)
	_ = f.Close()

	tmpDir := t.TempDir()
	dstPath := filepath.Join(tmpDir, "downloaded.bin")

	var progressCalls []int64
	err = DownloadFile(client, "/download-big.bin", dstPath, func(transferred, total int64) {
		progressCalls = append(progressCalls, transferred)
	})
	require.NoError(t, err)
	require.NotEmpty(t, progressCalls)
	assert.Equal(t, int64(len(content)), progressCalls[len(progressCalls)-1])
}

func TestDownloadFile_RemoteNotFound(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	tmpDir := t.TempDir()
	dstPath := filepath.Join(tmpDir, "output.txt")

	err := DownloadFile(client, "/nonexistent-remote.txt", dstPath, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open remote")
}

func TestDownloadFile_CreatesLocalDirs(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	f, err := client.Create("/remote-to-dl.txt")
	require.NoError(t, err)
	_, _ = f.Write([]byte("data"))
	_ = f.Close()

	tmpDir := t.TempDir()
	dstPath := filepath.Join(tmpDir, "newsub", "nested", "file.txt")

	err = DownloadFile(client, "/remote-to-dl.txt", dstPath, nil)
	require.NoError(t, err)

	info, err := os.Stat(dstPath)
	require.NoError(t, err)
	assert.False(t, info.IsDir())
}

func TestRemoveFile(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	f, err := client.Create("/todelete.txt")
	require.NoError(t, err)
	_ = f.Close()

	err = RemoveFile(client, "/todelete.txt")
	require.NoError(t, err)

	_, err = client.Stat("/todelete.txt")
	assert.Error(t, err)
}

func TestRemoveFile_NotFound(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := RemoveFile(client, "/nonexistent-file.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "remove")
}

func TestRemoveDir(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	_ = client.Mkdir("/toremove-dir")

	err := RemoveDir(client, "/toremove-dir")
	require.NoError(t, err)

	_, err = client.Stat("/toremove-dir")
	assert.Error(t, err)
}

func TestRemoveDir_NotFound(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := RemoveDir(client, "/nonexistent-dir")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "remove dir")
}

func TestMkdir(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := Mkdir(client, "/newdir")
	require.NoError(t, err)

	info, err := client.Stat("/newdir")
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestMkdir_Nested(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := Mkdir(client, "/a/b/c")
	require.NoError(t, err)

	info, err := client.Stat("/a/b/c")
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestCreateFile(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := CreateFile(client, "/created.txt")
	require.NoError(t, err)

	info, err := client.Stat("/created.txt")
	require.NoError(t, err)
	assert.False(t, info.IsDir())
	assert.Equal(t, int64(0), info.Size())
}

func TestCreateFile_AlreadyExists(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	file, err := client.Create("/existing.txt")
	require.NoError(t, err)
	require.NoError(t, file.Close())

	err = CreateFile(client, "/existing.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create")
}

func TestRename(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	f, err := client.Create("/oldname.txt")
	require.NoError(t, err)
	_, _ = f.Write([]byte("rename test"))
	_ = f.Close()

	err = Rename(client, "/oldname.txt", "/newname.txt")
	require.NoError(t, err)

	_, err = client.Stat("/oldname.txt")
	assert.Error(t, err)

	info, err := client.Stat("/newname.txt")
	require.NoError(t, err)
	assert.False(t, info.IsDir())
}

func TestRename_SourceNotFound(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := Rename(client, "/nonexistent.txt", "/target.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rename")
}

func TestOverwriteRemoteFile(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	for path, content := range map[string]string{"/partial.txt": "new", "/target.txt": "old"} {
		file, err := client.Create(path)
		require.NoError(t, err)
		_, err = file.Write([]byte(content))
		require.NoError(t, err)
		require.NoError(t, file.Close())
	}

	require.NoError(t, OverwriteRemoteFile(client, "/partial.txt", "/target.txt"))
	target, err := client.Open("/target.txt")
	require.NoError(t, err)
	content, err := io.ReadAll(target)
	require.NoError(t, err)
	require.NoError(t, target.Close())
	assert.Equal(t, "new", string(content))
}

func TestProgressWriter_NilCallback(t *testing.T) {
	var dst bytes.Buffer
	pw := &progressWriter{ctx: context.Background(), dst: &dst, total: 5}

	n, err := pw.Write([]byte("hello"))
	require.NoError(t, err)
	assert.Equal(t, 5, n)
	assert.Equal(t, int64(5), pw.total)
	assert.Equal(t, int64(5), pw.written)
	assert.Equal(t, "hello", dst.String())
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) {
	return max(0, len(p)-1), nil
}

type errorWriter struct {
	err error
}

func (w errorWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestProgressWriterHandlesShortWrite(t *testing.T) {
	pw := &progressWriter{ctx: context.Background(), dst: shortWriter{}, total: 5}

	n, err := pw.Write([]byte("hello"))

	assert.Equal(t, 4, n)
	assert.ErrorIs(t, err, io.ErrShortWrite)
	assert.Equal(t, int64(4), pw.written)
}

func TestProgressWriterReportsDestinationError(t *testing.T) {
	writeErr := errors.New("write failed")
	pw := &progressWriter{ctx: context.Background(), dst: errorWriter{err: writeErr}, total: 5}

	_, err := pw.Write([]byte("hello"))

	assert.ErrorIs(t, err, writeErr)
}

func TestProgressWriterStopsAfterContextCancellation(t *testing.T) {
	var dst bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pw := &progressWriter{ctx: ctx, dst: &dst, total: 5}

	_, err := pw.Write([]byte("hello"))

	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, dst.String())
}

func TestMkdirError(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	client.Close()
	defer cw.Close()

	err := Mkdir(client, "/test")
	assert.Error(t, err)
}

func TestUploadFile_CreateRemoteError(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	err := UploadFile(client, "/nonexistent-local-file-for-upload", "/remote.txt", nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "open local")
}

func TestDownloadFile_OpenLocalError(t *testing.T) {
	addr, cleanup := startSFTPServer(t)
	defer cleanup()
	cw, client := connectSFTP(t, addr)
	defer cw.Close()
	defer client.Close()

	f, err := client.Create("/remote-for-dl.txt")
	require.NoError(t, err)
	_, _ = f.Write([]byte("data"))
	_ = f.Close()

	err = DownloadFile(client, "/remote-for-dl.txt", "/dev/null/output.txt", nil)
	assert.Error(t, err)
}
