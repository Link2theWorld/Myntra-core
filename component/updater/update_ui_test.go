package updater

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	C "github.com/metacubex/mihomo/constant"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadUIKeepsInstalledFilesWhenArchiveHasNoFiles(t *testing.T) {
	home := t.TempDir()
	previousHome := C.Path.HomeDir()
	C.SetHomeDir(home)
	t.Cleanup(func() { C.SetHomeDir(previousHome) })

	archive := func(withFiles bool) []byte {
		var buf bytes.Buffer
		writer := zip.NewWriter(&buf)
		_, err := writer.Create("dashboard/assets/")
		require.NoError(t, err)
		if withFiles {
			entry, err := writer.Create("dashboard/index.html")
			require.NoError(t, err)
			_, err = entry.Write([]byte("updated dashboard"))
			require.NoError(t, err)
		}
		require.NoError(t, writer.Close())
		return buf.Bytes()
	}
	empty, valid := archive(false), archive(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/valid" {
			_, _ = w.Write(valid)
			return
		}
		_, _ = w.Write(empty)
	}))
	defer server.Close()

	uiPath := filepath.Join(home, "ui")
	require.NoError(t, os.Mkdir(uiPath, 0o755))
	index := filepath.Join(uiPath, "index.html")
	require.NoError(t, os.WriteFile(index, []byte("installed dashboard"), 0o644))

	u := NewUiUpdater(uiPath, server.URL+"/empty", "")
	assert.ErrorContains(t, u.DownloadUI(), "no files")
	data, err := os.ReadFile(index)
	assert.NoError(t, err)
	assert.Equal(t, "installed dashboard", string(data))

	u = NewUiUpdater(uiPath, server.URL+"/valid", "")
	require.NoError(t, u.DownloadUI())
	data, err = os.ReadFile(index)
	require.NoError(t, err)
	require.Equal(t, "updated dashboard", string(data))
}

func TestDownloadUIRejectsUnsuccessfulHTTPResponse(t *testing.T) {
	home := t.TempDir()
	previousHome := C.Path.HomeDir()
	C.SetHomeDir(home)
	t.Cleanup(func() { C.SetHomeDir(previousHome) })

	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entry, err := writer.Create("dashboard/index.html")
	require.NoError(t, err)
	_, err = entry.Write([]byte("updated dashboard"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/unavailable" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_, _ = w.Write(buf.Bytes())
	}))
	defer server.Close()

	uiPath := filepath.Join(home, "ui")
	require.NoError(t, os.Mkdir(uiPath, 0o755))
	index := filepath.Join(uiPath, "index.html")
	require.NoError(t, os.WriteFile(index, []byte("installed dashboard"), 0o644))

	u := NewUiUpdater(uiPath, server.URL+"/unavailable", "")
	assert.ErrorContains(t, u.DownloadUI(), "503")
	data, err := os.ReadFile(index)
	require.NoError(t, err)
	assert.Equal(t, "installed dashboard", string(data))

	u = NewUiUpdater(uiPath, server.URL+"/available", "")
	require.NoError(t, u.DownloadUI())
	data, err = os.ReadFile(index)
	require.NoError(t, err)
	assert.Equal(t, "updated dashboard", string(data))
}
