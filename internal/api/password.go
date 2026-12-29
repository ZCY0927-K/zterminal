package api

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// 与网页 String.prototype.trim 的字符集合一致。
func trimWebInput(value string) string {
	return strings.Trim(value,
		"\u0009\u000a\u000b\u000c\u000d\u0020\u00a0\u1680"+
			"\u2000\u2001\u2002\u2003\u2004\u2005\u2006"+
			"\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff")
}

// 与网页协议一致：首尾空白处理、UTF-8、SHA-256、小写十六进制。
// 摘要也是敏感登录凭据，不记录、不打印。
func hashLoginPassword(password string) string {
	sum := sha256.Sum256([]byte(trimWebInput(password)))
	return hex.EncodeToString(sum[:])
}
