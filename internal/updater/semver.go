package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// SemVer 表示三段式语义化版本号，支持可选预发布标签（遵循 SemVer 2.0.0：预发布 < 正式版）。
type SemVer struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
}

// ParseSemVer 解析严格 x.y.z（可带可选 v/V 前缀与 -prerelease/+build）版本号；
// 当 allowTwoSegments 为 true 时，允许将旧版 x.y 归一化为 x.y.0。
func ParseSemVer(raw string, allowTwoSegments bool) (SemVer, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	prerelease := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		prerelease = strings.TrimSpace(s[idx+1:])
		s = s[:idx]
		if prerelease == "" {
			return SemVer{}, fmt.Errorf("版本号 %q 的预发布标签不能为空", raw)
		}
	}
	if s == "" {
		return SemVer{}, fmt.Errorf("版本号不能为空")
	}

	parts := strings.Split(s, ".")
	if len(parts) == 2 && allowTwoSegments {
		parts = append(parts, "0")
	}
	if len(parts) != 3 {
		return SemVer{}, fmt.Errorf("版本号 %q 必须为 x.y.z 格式", raw)
	}

	var nums [3]int
	for i, part := range parts {
		if part == "" {
			return SemVer{}, fmt.Errorf("版本号 %q 包含空字段", raw)
		}
		for _, ch := range part {
			if ch < '0' || ch > '9' {
				return SemVer{}, fmt.Errorf("版本号 %q 包含非数字字符", raw)
			}
		}
		v, err := strconv.Atoi(part)
		if err != nil || v < 0 {
			return SemVer{}, fmt.Errorf("版本号 %q 数值无效", raw)
		}
		nums[i] = v
	}

	return SemVer{
		Major:      nums[0],
		Minor:      nums[1],
		Patch:      nums[2],
		Prerelease: prerelease,
	}, nil
}

// Compare 比较两个版本号，v < other 返回 -1，v == other 返回 0，v > other 返回 1。
func (v SemVer) Compare(other SemVer) int {
	if v.Major != other.Major {
		if v.Major < other.Major {
			return -1
		}
		return 1
	}
	if v.Minor != other.Minor {
		if v.Minor < other.Minor {
			return -1
		}
		return 1
	}
	if v.Patch != other.Patch {
		if v.Patch < other.Patch {
			return -1
		}
		return 1
	}
	if v.Prerelease == other.Prerelease {
		return 0
	}
	if v.Prerelease == "" {
		return 1
	}
	if other.Prerelease == "" {
		return -1
	}
	return comparePrerelease(v.Prerelease, other.Prerelease)
}

func comparePrerelease(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		switch {
		case errA == nil && errB == nil:
			if na < nb {
				return -1
			}
			return 1
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		default:
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	if len(pa) < len(pb) {
		return -1
	}
	if len(pa) > len(pb) {
		return 1
	}
	return 0
}

// String 返回规范化字符串。
func (v SemVer) String() string {
	base := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Prerelease != "" {
		return base + "-" + v.Prerelease
	}
	return base
}

// CompareVersionStrings 比较两个版本字符串（支持两段兼容归一化）。
func CompareVersionStrings(a, b string, allowTwoSegments bool) (int, error) {
	va, err := ParseSemVer(a, allowTwoSegments)
	if err != nil {
		return 0, err
	}
	vb, err := ParseSemVer(b, allowTwoSegments)
	if err != nil {
		return 0, err
	}
	return va.Compare(vb), nil
}
