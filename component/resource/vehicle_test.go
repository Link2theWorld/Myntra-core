package resource

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/stretchr/testify/require"
)

func TestHTTPVehicleRejectsOversizedProvider(t *testing.T) {
	const firstRule = "example.com\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, firstRule)
		w.(http.Flusher).Flush()
		if req.URL.Path == "/oversized" {
			fmt.Fprint(w, "example.net\n")
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	exact := NewHTTPVehicle(server.URL+"/exact", "", "", nil, time.Second, int64(len(firstRule)))
	buf, _, err := exact.Read(ctx, utils.HashType{})
	require.NoError(t, err)
	require.Equal(t, firstRule, string(buf))

	oversized := NewHTTPVehicle(server.URL+"/oversized", "", "", nil, time.Second, int64(len(firstRule)))
	buf, hash, err := oversized.Read(ctx, utils.HashType{})
	require.ErrorContains(t, err, "size limit")
	require.Empty(t, buf)
	require.False(t, hash.IsValid())
}
