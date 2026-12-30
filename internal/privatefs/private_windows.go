//go:build windows

package privatefs

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sort"
	"unsafe"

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
	if err != nil || owner == nil {
		return errors.New("无法检查 Windows 私有存储所有者")
	}
	if owner.String() == sid {
		return nil
	}

	admins, err := windows.CreateWellKnownSid(
		windows.WinBuiltinAdministratorsSid,
	)
	if err != nil {
		return err
	}
	if owner.String() == admins.String() {
		// Token(0) 检查当前有效令牌。
		// 管理员组必须处于启用状态，不能仅是 deny-only 成员。
		member, err := windows.Token(0).IsMember(admins)
		if err == nil && member {
			return nil
		}
	}
	return errors.New("私有存储所有者不属于当前用户可接受的范围")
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

	control, _, err := actual.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return errors.New("Windows 私有 DACL 未禁止继承")
	}

	want, err := aclEntries(expected, target)
	if err != nil {
		return err
	}
	got, err := aclEntries(actual, target)
	if err != nil {
		return err
	}
	if len(got) != len(want) {
		return errors.New("Windows 私有 DACL 授权数量不符合要求")
	}
	for i := range want {
		if got[i] != want[i] {
			return errors.New("Windows 私有 DACL 含额外或不符合要求的授权")
		}
	}
	return nil
}

// 从 Windows 提供的有效 ACE 中提取 SID、权限和标记。
// 比较规范化后的条目，不依赖 SDDL 文本或 ACE 顺序。
func aclEntries(sd *windows.SECURITY_DESCRIPTOR, target string) ([]string, error) {
	info, err := os.Lstat(target)
	if err != nil {
		return nil, err
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount == 0 {
		return nil, errors.New("不接受缺失、空或无效 DACL")
	}
	if acl.AceCount > 16 {
		return nil, errors.New("私有 DACL 授权条目过多")
	}

	var entries []string
	for index := uint32(0); index < uint32(acl.AceCount); index++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, index, &ace); err != nil || ace == nil {
			return nil, errors.New("无法读取 Windows ACE")
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return nil, errors.New("私有 DACL 含不支持的 ACE 类型")
		}

		// 只接受 OI/CI 标记，不接受 inherited、inherit-only 等标记。
		if ace.Header.AceFlags & ^uint8(3) != 0 {
			return nil, errors.New("私有 DACL 含不允许的继承标记")
		}
		size := int(ace.Header.AceSize)
		if size < 16 || size > 1024 {
			return nil, errors.New("Windows ACE 长度异常")
		}

		// ACCESS_ALLOWED_ACE：4 字节头、4 字节权限，随后是 SID。
		data := unsafe.Slice((*byte)(unsafe.Pointer(ace)), size)
		sidLength := 8 + 4*int(data[9])
		if data[8] != 1 || data[9] > 15 || 8+sidLength != size {
			return nil, errors.New("Windows ACE 的 SID 长度异常")
		}

		mask := binary.LittleEndian.Uint32(data[4:8])
		// Windows 文件对象可能将 GENERIC_ALL 映射为 FILE_ALL_ACCESS。
		if mask&0x10000000 != 0 {
			mask = (mask &^ uint32(0x10000000)) | 0x001f01ff
		}
		flags := ace.Header.AceFlags
		// OI/CI 对普通文件没有继承意义；Windows 可能去掉它们。
		// 其他不允许的标记已在前面的检查中拒绝。
		if !info.IsDir() {
			flags &^= 3
		}
		entry := fmt.Sprintf("%s:%08x:%02x",
			hex.EncodeToString(data[8:]),
			mask, flags)
		entries = append(entries, entry)
	}
	sort.Strings(entries)
	return entries, nil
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
