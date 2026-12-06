package route

import (
	"errors"
	"io"
	"os"
	"testing"
	"time"

	sysmemory "github.com/metacubex/mihomo/component/memory"

	"github.com/metacubex/http"
	"github.com/metacubex/http/httptest"
	"github.com/stretchr/testify/require"
)

type oneSampleRecorder struct {
	*httptest.ResponseRecorder
}

func (r oneSampleRecorder) Write(data []byte) (int, error) {
	n, _ := r.ResponseRecorder.Write(data)
	return n, io.ErrClosedPipe
}

func TestConnectionsSnapshotDuringMemorySampling(t *testing.T) {
	_, err := sysmemory.GetMemoryInfo(int32(os.Getpid()))
	if errors.Is(err, sysmemory.ErrNotImplementedError) {
		t.Skip("memory sampling not implemented")
	}
	require.NoError(t, err)

	controller := router(false, "", "", Cors{})
	memoryResponse := oneSampleRecorder{httptest.NewRecorder()}
	connectionsResponse := httptest.NewRecorder()
	done := make(chan struct{}, 2)
	go func() {
		controller.ServeHTTP(memoryResponse, httptest.NewRequest(http.MethodGet, "/memory", nil))
		done <- struct{}{}
	}()
	go func() {
		controller.ServeHTTP(connectionsResponse, httptest.NewRequest(http.MethodGet, "/connections", nil))
		done <- struct{}{}
	}()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-timeout.C:
			t.Fatal("controller requests did not finish")
		}
	}

	require.Equal(t, http.StatusOK, memoryResponse.Code)
	require.Contains(t, memoryResponse.Body.String(), `"inuse":0`)
	require.Equal(t, http.StatusOK, connectionsResponse.Code)
	require.Contains(t, connectionsResponse.Body.String(), `"memory":`)
}
