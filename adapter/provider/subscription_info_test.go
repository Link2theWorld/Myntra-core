package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"

	"github.com/stretchr/testify/require"
)

func TestProviderSubscriptionInfoDuringRefresh(t *testing.T) {
	const homeEnv = "MIHOMO_TEST_SUBSCRIPTION_INFO_HOME"
	home := os.Getenv(homeEnv)
	if home == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.timeout=8s")
		cmd.Env = append(os.Environ(), homeEnv+"="+t.TempDir())
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
		return
	}
	C.SetHomeDir(home)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=10; download=20; total=100")
		fmt.Fprint(w, "proxy")
	}))
	defer server.Close()

	p, err := NewProxySetProvider("subscription", 0, nil, func(data []byte) ([]C.Proxy, error) {
		return directProxies(string(data)), nil
	}, resource.NewHTTPVehicle(server.URL, filepath.Join(home, "proxies"), "", nil, 2*time.Second, 0),
		NewHealthCheck(nil, "", 0, 0, true, nil))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, p.Close()) })

	require.Nil(t, p.GetSubscriptionInfo())
	want := &SubscriptionInfo{Upload: 10, Download: 20, Total: 100}
	done := make(chan error, 1)
	go func() { done <- p.Update() }()
	observed := p.GetSubscriptionInfo()
	require.NoError(t, <-done)
	if observed != nil {
		require.Equal(t, want, observed)
	}
	require.Equal(t, want, p.GetSubscriptionInfo())

	data, err := json.Marshal(p)
	require.NoError(t, err)
	var snapshot struct {
		SubscriptionInfo *SubscriptionInfo
	}
	require.NoError(t, json.Unmarshal(data, &snapshot))
	require.Equal(t, want, snapshot.SubscriptionInfo)
}
