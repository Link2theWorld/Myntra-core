package ntp

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	mihomoNtp "github.com/metacubex/mihomo/ntp"

	"github.com/stretchr/testify/require"
)

func TestRecreateKeepsNewNTPOffsetAfterOldReply(t *testing.T) {
	defer ReCreateNTPService("", 0, "", nil, false)
	oldServer := listenNTP(t)
	newServer := listenNTP(t)

	ReCreateNTPService(oldServer.LocalAddr().String(), 1, "", nil, false)
	oldClient := readNTPRequest(t, oldServer)

	ReCreateNTPService(newServer.LocalAddr().String(), 1, "", nil, false)
	newClient := readNTPRequest(t, newServer)
	replyNTP(t, newServer, newClient, 20*time.Second)
	newOffset := func() bool {
		offset := mihomoNtp.GetOffset()
		return offset > 19*time.Second && offset < 21*time.Second
	}
	require.Eventually(t, newOffset, time.Second, 10*time.Millisecond, "replacement server did not update the offset")

	replyNTP(t, oldServer, oldClient, -20*time.Second)
	require.Never(t, func() bool { return !newOffset() }, 250*time.Millisecond, 10*time.Millisecond,
		"old server changed the replacement offset")

	ReCreateNTPService("", 0, "", nil, false)
	require.Zero(t, mihomoNtp.GetOffset())
}

func listenNTP(t *testing.T) *net.UDPConn {
	t.Helper()
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { server.Close() })
	require.NoError(t, server.SetDeadline(time.Now().Add(3*time.Second)))
	return server
}

func readNTPRequest(t *testing.T, server *net.UDPConn) *net.UDPAddr {
	t.Helper()
	var request [48]byte
	n, client, err := server.ReadFromUDP(request[:])
	require.NoError(t, err)
	require.Equal(t, len(request), n)
	return client
}

func replyNTP(t *testing.T, server *net.UDPConn, client *net.UDPAddr, offset time.Duration) {
	t.Helper()
	var response [48]byte
	response[0] = 4<<3 | 4
	response[1] = 1
	adjusted := time.Now().Add(offset)
	seconds := uint64(adjusted.Unix() + 2208988800)
	timestamp := seconds<<32 | (uint64(adjusted.Nanosecond())<<32)/1_000_000_000
	binary.BigEndian.PutUint64(response[32:40], timestamp)
	binary.BigEndian.PutUint64(response[40:48], timestamp)
	_, err := server.WriteToUDP(response[:], client)
	require.NoError(t, err)
}
