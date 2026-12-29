package api

import "testing"

func TestPasswordKnownSHA256Vector(t *testing.T) {
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if hashLoginPassword("abc") != want {
		t.Fatal("SHA-256 输出不符合标准")
	}
	if hashLoginPassword("\t abc \n") != want {
		t.Fatal("首尾空白处理不符合网页规则")
	}
}

func TestPasswordPreservesInternalSpaces(t *testing.T) {
	if trimWebInput(" a b ") != "a b" {
		t.Fatal("不能删除内部空格")
	}
	if hashLoginPassword("a b") == hashLoginPassword("ab") {
		t.Fatal("不同密码不能因去除内部空格而变成相同输入")
	}
}

func TestWebTrimCharacters(t *testing.T) {
	if trimWebInput("\ufeff\u3000abc\u00a0") != "abc" {
		t.Fatal("网页空白字符处理不一致")
	}
	if trimWebInput("\u0085abc\u0085") != "\u0085abc\u0085" {
		t.Fatal("不能删除网页 trim 不处理的字符")
	}
}
