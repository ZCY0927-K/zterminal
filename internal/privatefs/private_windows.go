//go:build windows

package privatefs

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func inspect(target string) error {
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 ||
		(!info.IsDir() && !info.Mode().IsRegular()) {
		return errors.New("私有存储不能是链接或特殊文件")
	}

	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return errors.New("Windows 路径不合法")
	}
	attributes, err := windows.GetFileAttributes(name)
	if err != nil {
		return err
	}
	if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("私有存储不能是 Windows 重解析点")
	}
	return nil
}

func currentSID() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

func checkOwner(target, sid string) error {
	sd, err := windows.GetNamedSecurityInfo(
		target, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION,
	)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || owner.String() != sid {
		return errors.New("私有存储必须由当前 Windows 用户所有")
	}
	return nil
}

func expectedDescriptor(sid string) (*windows.SECURITY_DESCRIPTOR, error) {
	// P 禁止继承；OI/CI 让新建子文件和目录继承私有权限。
	// FA 为完全控制。只授权当前用户、SYSTEM、管理员组。
	return windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;" + sid +
			")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)",
	)
}

func Check(target string) error {
	if err := inspect(target); err != nil {
		return err
	}
	sid, err := currentSID()
	if err != nil {
		return err
	}
	if err := checkOwner(target, sid); err != nil {
		return err
	}
	expected, err := expectedDescriptor(sid)
	if err != nil {
		return err
	}
	actual, err := windows.GetNamedSecurityInfo(
		target, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return err
	}

	// 严格验证本工具签发的规范 ACL。
	// 即使其他 ACL 可能同样安全，也先拒绝，不默认放行。
	if actual.String() != expected.String() {
		return errors.New("Windows 私有存储 ACL 与工具要求不一致")
	}
	return nil
}

func Protect(target string) error {
	if err := inspect(target); err != nil {
		return err
	}
	sid, err := currentSID()
	if err != nil {
		return err
	}
	if err := checkOwner(target, sid); err != nil {
		return err
	}
	expected, err := expectedDescriptor(sid)
	if err != nil {
		return err
	}
	dacl, _, err := expected.DACL()
	if err != nil || dacl == nil {
		return errors.New("无法生成 Windows 私有 ACL")
	}
	if err := windows.SetNamedSecurityInfo(
		target,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|
			windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil,
	); err != nil {
		return err
	}
	return Check(target)
}
