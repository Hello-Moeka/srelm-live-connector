package plugin

import (
	"fmt"
	"sort"
)

// knownPermissions 是清单 permissions 允许的键集合。
// 未知键一律拒绝，避免拼写错误导致插件误以为已获得授权。
var knownPermissions = map[string]bool{
	"keyboardMouse": true,
	"overlay":       true,
	"network":       true,
}

// CheckPermissions 只做声明检查：要键鼠/叠加/网络必须在清单里声明。
// want* 由调用方（底座启动路径）根据本次授予的能力传入；
// 缺权限时返回错误，调用方必须拒绝启动。
func CheckPermissions(m Manifest, wantKeyboardMouse, wantOverlay, wantNetwork bool) error {
	p := m.Permissions
	if wantKeyboardMouse && !p["keyboardMouse"] {
		return fmt.Errorf("插件 %s 未声明 keyboardMouse 权限", m.Name)
	}
	if wantOverlay && !p["overlay"] {
		return fmt.Errorf("插件 %s 未声明 overlay 权限", m.Name)
	}
	if wantNetwork && !p["network"] {
		return fmt.Errorf("插件 %s 未声明 network 权限", m.Name)
	}
	return nil
}

// ValidatePermissionDeclarations 拒绝清单中未知权限键。
// 已知键的值只接受布尔语义：缺失或 false 视为未授予。
func ValidatePermissionDeclarations(m Manifest) error {
	var unknown []string
	for key := range m.Permissions {
		if !knownPermissions[key] {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("插件 %s 声明了未知权限：%v（仅允许 keyboardMouse/overlay/network）", m.Name, unknown)
	}
	return nil
}

// 安全边界说明：插件是与底座同 Windows 用户运行的普通原生进程，
// 底座无法在 OS 层阻止它调用键鼠钩子、创建覆盖窗口或访问网络。
// 这里的门禁是“声明门禁”：未声明能力的插件不被启动，
// 已声明能力的插件视为经用户审核后授予；真正的进程隔离
// （不同用户/AppContainer/沙箱）不在本层实现。
