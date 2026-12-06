package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"

	"github.com/stretchr/testify/require"
)

func TestProviderMarshalDuringUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxies")
	p, err := NewProxySetProvider("subscription", 0, nil, func(data []byte) ([]C.Proxy, error) {
		return directProxies(string(data)), nil
	}, resource.NewFileVehicle(path), NewHealthCheck(nil, "", 0, 0, true, nil))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, p.Close()) })

	require.NoError(t, os.WriteFile(path, []byte("original"), 0o600))
	require.NoError(t, p.Update())
	require.NoError(t, os.WriteFile(path, []byte("replacement"), 0o600))

	done := make(chan error, 1)
	go func() { done <- p.Update() }()
	_, marshalErr := json.Marshal(p)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("provider update did not finish")
	}
	require.NoError(t, marshalErr)

	data, err := json.Marshal(p)
	require.NoError(t, err)
	var snapshot struct {
		UpdatedAt time.Time
	}
	require.NoError(t, json.Unmarshal(data, &snapshot))
	require.False(t, snapshot.UpdatedAt.IsZero())
	require.True(t, snapshot.UpdatedAt.Equal(p.UpdatedAt()))
}
