package base62

import "strings"

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func Encode(n int64) string {
	if n == 0 {
		return string(alphabet[0])
	}

	result := []byte{}
	for n > 0 {
		result = append([]byte{alphabet[n%62]}, result...)
		n /= 62
	}
	return string(result)
}

func Decode(s string) int64 {
	var result int64
	for _, r := range s {
		idx := strings.IndexRune(alphabet, r)
		if idx == -1 {
			continue
		}
		result = result*62 + int64(idx)
	}
	return result
}

func indexOf(r rune) int {
	for i, c := range alphabet {
		if c == r {
			return i
		}
	}
	return -1
}
