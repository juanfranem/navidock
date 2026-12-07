package outbound

import "sync"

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

func isPublicForTest(addr string) bool {
	_, ok := publicForTest.Load(addr)
	return ok
}
