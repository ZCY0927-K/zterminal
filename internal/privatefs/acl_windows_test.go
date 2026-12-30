//go:build windows

package privatefs

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func setTestDACL(t *testing.T, target, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		t.Fatal("测试 DACL 无效")
	}
	if err := windows.SetNamedSecurityInfo(
		target, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|
			windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil,
	); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsACLOrderAndExtraAccess(t *testing.T) {
	target := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Protect(target); err != nil {
		t.Fatal(err)
	}
	sid, err := currentSID()
	if err != nil {
		t.Fatal(err)
	}

	// 相同权限、不同 ACE 顺序仍应通过。
	setTestDACL(t, target,
		"D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;FA;;;"+sid+")")
	if err := Check(target); err != nil {
		t.Fatalf("安全 ACL 的条目顺序不应影响验证：%v", err)
	}

	// 增加 Everyone 读取权限必须拒绝。
	setTestDACL(t, target,
		"D:P(A;OICI;FA;;;"+sid+
			")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;GR;;;WD)")
	if err := Check(target); err == nil {
		t.Fatal("不能接受 Everyone 授权")
	}
	if err := Protect(target); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsPrivateTempFile(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Protect(directory); err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(directory, "empty-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	// 在写入模拟凭据前保护临时文件。
	if err := Protect(file.Name()); err != nil {
		t.Fatal(err)
	}
	if err := Check(file.Name()); err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("fake-test-data"); err != nil {
		t.Fatal(err)
	}
}
