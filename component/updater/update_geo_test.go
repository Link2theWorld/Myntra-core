package updater

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"

	"github.com/stretchr/testify/require"
)

func TestGeoUpdaterRetriesAfterInitialFailure(t *testing.T) {
	home := C.Path.HomeDir()
	t.Cleanup(func() { C.SetHomeDir(home) })
	C.SetHomeDir(t.TempDir())

	stale := time.Now().Add(-24 * time.Hour)
	require.NoError(t, os.WriteFile(C.Path.GeoIP(), nil, 0o600))
	require.NoError(t, os.Chtimes(C.Path.GeoIP(), stale, stale))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ticks := make(chan time.Time, 1)
	ticks <- time.Now()

	attempts := 0
	runGeoUpdater(ctx, ticks, time.Hour, func() error {
		attempts++
		if attempts == 1 {
			return errors.New("temporary download failure")
		}
		cancel()
		return nil
	})
	require.Equal(t, 2, attempts, "expected an initial update and one scheduled retry")
}
