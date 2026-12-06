package service

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMonitorBlocksNonPublicResolvedAddresses(t *testing.T) {
	for _, raw := range []string{
		"127.0.0.1", "10.0.0.1", "100.100.100.200", "168.63.129.16",
		"169.254.169.254", "192.0.2.1", "198.18.0.1", "198.51.100.1",
		"203.0.113.1", "224.1.2.3", "240.0.0.1", "255.255.255.255",
		"::1", "::ffff:198.18.0.1", "64:ff9b::a00:1", "2001:db8::1",
		"2002:7f00:1::", "3fff::1", "fc00::1", "ff02::1",
	} {
		t.Run(raw, func(t *testing.T) {
			require.True(t, isPrivateIP(net.ParseIP(raw)))
			blocked, err := isPrivateOrLoopbackHost(context.Background(), raw)
			require.NoError(t, err)
			require.True(t, blocked)
			require.ErrorIs(t, validateEndpoint("https://"+net.JoinHostPort(raw, "443")+"/v1"), ErrChannelMonitorEndpointPrivate)
			conn, err := safeDialContext(context.Background(), "tcp", net.JoinHostPort(raw, "443"))
			require.ErrorContains(t, err, "blocked by SSRF policy")
			require.Nil(t, conn)
		})
	}
	require.True(t, isPrivateIP(nil))
	for _, raw := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		require.False(t, isPrivateIP(net.ParseIP(raw)), raw)
	}
	for _, host := range []string{"LOCALHOST.", " metadata.google.internal. ", "instance-data.ec2.internal."} {
		require.True(t, isBlockedHostname(host), host)
	}
}
