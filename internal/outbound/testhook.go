package outbound

import (
	"crypto/x509"
	"sync"
	"sync/atomic"
)

// publicForTest holds "ip:port" addresses NoLocalAfterPublic counts as
// public. Only tests add to it: httptest servers listen on loopback, so a
// public → local redirect could not be exercised offline otherwise.
var publicForTest sync.Map

// SetPublicForTest makes NoLocalAfterPublic count connections to addr
// ("ip:port", e.g. an httptest server's listener) as public until the
// returned function is called. For tests only; nothing else calls it.
func SetPublicForTest(addr string) (restore func()) {
	publicForTest.Store(addr, true)
	return func() { publicForTest.Delete(addr) }
}

// rootsForTest, when set, are the trusted roots of every client made after it
// is set, so a test can serve https from httptest.NewTLSServer. nil means the
// system roots.
var rootsForTest atomic.Pointer[x509.CertPool]

// SetRootsForTest makes clients trust pool until the returned function is
// called. For tests only; nothing else calls it.
func SetRootsForTest(pool *x509.CertPool) (restore func()) {
	rootsForTest.Store(pool)
	return func() { rootsForTest.Store(nil) }
}

func isPublicForTest(addr string) bool {
	_, ok := publicForTest.Load(addr)
	return ok
}
