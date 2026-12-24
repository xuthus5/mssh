package ssh

import (
	"net"
	"sync/atomic"
)

// transportActivity counts successful inbound reads from the underlying SSH
// transport. Inbound bytes are stronger liveness evidence than a local write
// because they prove the peer side is still delivering data.
type transportActivity struct {
	inboundReads atomic.Uint64
}

func (activity *transportActivity) recordInboundRead() {
	if activity == nil {
		return
	}
	activity.inboundReads.Add(1)
}

func (activity *transportActivity) snapshot() uint64 {
	if activity == nil {
		return 0
	}
	return activity.inboundReads.Load()
}

func (activity *transportActivity) advancedSince(snapshot uint64) bool {
	return activity != nil && activity.snapshot() > snapshot
}

type activityTrackingConn struct {
	net.Conn
	activity *transportActivity
}

func newActivityTrackingConn(conn net.Conn) *activityTrackingConn {
	return &activityTrackingConn{Conn: conn, activity: &transportActivity{}}
}

func (conn *activityTrackingConn) Read(buffer []byte) (int, error) {
	read, err := conn.Conn.Read(buffer)
	if read > 0 {
		conn.activity.recordInboundRead()
	}
	return read, err
}
