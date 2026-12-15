package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// SemVer 表示三段式语义化版本号。
type SemVer struct {
	Major int
	Minor int
	Patch int
}

// ParseSemVer 解析严格 x.y.z（可带可选 v/V 前缀）版本号；
// 当 allowTwoSegments 为 true 时，允许将旧版 x.y 归一化为 x.y.0。
func ParseSemVer(raw string, allowTwoSegments bool) (SemVer, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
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
		Major: nums[0],
		Minor: nums[1],
		Patch: nums[2],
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
	return 0
}

// String 返回规范化三段式字符串。
func (v SemVer) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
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
