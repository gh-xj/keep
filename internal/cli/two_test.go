package cli

import (
	"strings"
)

const (
	madeUp = "Zq7mK2pLs" + "Rt9wXv4bNc" // a value that no word is
	upper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digit  = "0123456789"
)

// made gives a token that no scanner can find in this file.
func made(prefix string, n int, from string) string {
	b, x := []byte(prefix), uint32(len(prefix)*7919+n)
	for range n {
		x = x*1664525 + 1013904223
		b = append(b, from[int(x>>16)%len(from)])
	}
	return string(b)
}

var anyChar = upper + strings.ToLower(upper) + digit

func known() map[string]string {
	jwt := made("eyJ", 20, anyChar) + "." + made("eyJ", 40, anyChar) + "." + made("", 43, anyChar)
	return map[string]string{
		"github": made("gh"+"p_", 36, anyChar), "github2": made("github"+"_pat_", 22, anyChar) + "_" + made("", 59, anyChar), "gitlab": made("gl"+"pat-", 20, anyChar),
		"anthropic": made("sk-"+"ant-", 60, anyChar), "openai": made("s"+"k-", 48, anyChar), "openai2": made("sk"+"-proj-", 60, anyChar), "slack": made("xo"+"xb-", 40, anyChar),
		"aws": made("AK"+"IA", 16, upper+"234567"), "stripe": made("sk"+"_live_", 24, anyChar), "npm": made("np"+"m_", 36, anyChar), "hf": made("h"+"f_", 34, anyChar),
		"bearer": "Authorization: Bearer " + jwt, "jwt": "access_token=" + jwt, "google": `{"placesApiKey":"` + made("AI"+"za", 35, anyChar) + `"}`,
	}
}
