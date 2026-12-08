package release

import (
	"strconv"

	"github.com/juanfranem/navidock/internal/semver"
)

// ImageTags lists the image tags to push for v given the existing release
// versions (ADR 0053 Decision 3): always "X.Y.Z"; "X.Y" unless a greater
// patch of X.Y exists; "X" unless a greater X.*.* exists; "latest" unless a
// greater stable release exists. Existing pre-releases never block a
// floating tag, and a pre-release v gets only its exact tag.
func ImageTags(v semver.Version, existing []semver.Version) []string {
	tags := []string{v.String()}
	if len(v.Pre) > 0 {
		return tags
	}
	minor, major, latest := true, true, true
	for _, e := range existing {
		if len(e.Pre) > 0 || semver.Compare(e, v) <= 0 {
			continue
		}
		latest = false
		if e.Major == v.Major {
			major = false
			if e.Minor == v.Minor {
				minor = false
			}
		}
	}
	x := strconv.FormatUint(v.Major, 10)
	if minor {
		tags = append(tags, x+"."+strconv.FormatUint(v.Minor, 10))
	}
	if major {
		tags = append(tags, x)
	}
	if latest {
		tags = append(tags, "latest")
	}
	return tags
}
