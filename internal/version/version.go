package version

import (
	"strconv"
	"strings"
)

// Build-time metadata, injected via -ldflags in release builds.
var (
	Version   = "v0.1.1"
	Commit    = "dev"
	BuildTime = ""
)

// Repo is the single compile-time update repository; intentionally locked against runtime edits.
var Repo = "VOfficial404/Siyin-Next"

// DefaultRepo is a compatibility alias reflecting Repo at startup.
var DefaultRepo = Repo

type semver struct {
	major int
	minor int
	patch int
	pre   []string
	valid bool
}

func parseSemver(raw string) semver {
	s := strings.TrimSpace(raw)
	if s == "" {
		return semver{}
	}
	if s[0] == 'v' || s[0] == 'V' {
		s = s[1:]
	}
	// Strip build metadata (+...).
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	if s == "" {
		return semver{}
	}
	core := s
	var pre []string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		core = s[:idx]
		preRaw := s[idx+1:]
		if preRaw != "" {
			pre = strings.Split(preRaw, ".")
		}
	}
	parts := strings.Split(core, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return semver{}
	}
	nums := [3]int{}
	for i, p := range parts {
		if p == "" {
			return semver{}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semver{}
		}
		nums[i] = n
	}
	return semver{
		major: nums[0],
		minor: nums[1],
		patch: nums[2],
		pre:   pre,
		valid: true,
	}
}

func compareInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func comparePrerelease(a, b []string) int {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	// Per SemVer 2.0.0: a release without pre-release has higher precedence than one with pre-release.
	if len(a) == 0 {
		return 1
	}
	if len(b) == 0 {
		return -1
	}
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for i := 0; i < limit; i++ {
		if a[i] == b[i] {
			continue
		}
		ai, aErr := strconv.Atoi(a[i])
		bi, bErr := strconv.Atoi(b[i])
		switch {
		case aErr == nil && bErr == nil:
			if c := compareInt(ai, bi); c != 0 {
				return c
			}
		case aErr == nil && bErr != nil:
			// Numeric identifiers always have lower precedence than non-numeric identifiers.
			return -1
		case aErr != nil && bErr == nil:
			return 1
		default:
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return compareInt(len(a), len(b))
}

// CompareSemver compares two semantic version strings and returns -1 if a < b,
// 0 if a == b, and 1 if a > b.
// It tolerates leading "v"/"V", 1-to-3 numeric segments, pre-release suffixes,
// build metadata, and non-semver dev placeholders (treated as older than valid semver).
func CompareSemver(a, b string) int {
	sa := parseSemver(a)
	sb := parseSemver(b)
	switch {
	case sa.valid && sb.valid:
		if c := compareInt(sa.major, sb.major); c != 0 {
			return c
		}
		if c := compareInt(sa.minor, sb.minor); c != 0 {
			return c
		}
		if c := compareInt(sa.patch, sb.patch); c != 0 {
			return c
		}
		return comparePrerelease(sa.pre, sb.pre)
	case !sa.valid && !sb.valid:
		na := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(a), "v"))
		nb := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(b), "v"))
		if na == nb {
			return 0
		}
		if na < nb {
			return -1
		}
		return 1
	case !sa.valid:
		return -1
	default:
		return 1
	}
}
