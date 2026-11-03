package plugin

import "fmt"

// CheckPermissions 首版只做声明检查：要键鼠/叠加/网络必须在清单里声明。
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
