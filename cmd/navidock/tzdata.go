package main

// The zone database rides in the binary, so a calendar's TZIDs mean the same
// hours on a host without one (a plain Windows binary, a minimal container):
// M11e2, about 450 kB.
import _ "time/tzdata"
