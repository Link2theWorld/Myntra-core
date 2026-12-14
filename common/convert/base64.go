package convert

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
)

var (
	encRaw = base64.RawStdEncoding
	enc    = base64.StdEncoding
)

// DecodeBase64 try to decode content from the given bytes,
// which can be in base64.RawStdEncoding, base64.StdEncoding or just plaintext.
func DecodeBase64(buf []byte) []byte {
	result, err := tryDecodeBase64(buf)
	if err != nil {
		return buf
	}
	return result
}

func tryDecodeBase64(buf []byte) ([]byte, error) {
	dBuf := make([]byte, encRaw.DecodedLen(len(buf)))
	n, err := encRaw.Decode(dBuf, buf)
	if err != nil {
		n, err = enc.Decode(dBuf, buf)
		if err != nil {
			return nil, err
		}
	}
	return dBuf[:n], nil
}

func urlSafe(data string) string {
	return strings.NewReplacer("+", "-", "/", "_").Replace(data)
}

func decodeUrlSafe(data string) string {
	dcBuf, err := base64.RawURLEncoding.DecodeString(data)
	if err != nil {
		return ""
	}
	return string(dcBuf)
}

func TryDecodeBase64(s string) (decoded []byte, err error) {
	if strings.Contains(s, "=") {
		if decoded, err = base64.StdEncoding.DecodeString(s); err == nil {
			return
		}
		if decoded, err = base64.URLEncoding.DecodeString(s); err == nil {
			return
		}
	} else {
		if decoded, err = base64.RawStdEncoding.DecodeString(s); err == nil {
			return
		}
		if decoded, err = base64.RawURLEncoding.DecodeString(s); err == nil {
			return
		}
	}
	return nil, fmt.Errorf("invalid base64-encoded string")
}

// echConfigList returns a share link's ECH config list in the standard base64
// that ech-opts reads. The official Hysteria 2 client accepts the standard and
// URL alphabets, padded or not. A value none of them decodes is left out, so
// the node and the rest of its subscription still load, as they did before
// links carried ECH.
func echConfigList(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	list, err := TryDecodeBase64(value)
	if err != nil || len(list) == 0 {
		return "", false
	}
	return base64.StdEncoding.EncodeToString(list), true
}

// rawQueryValue returns the first value of key in rawQuery, keeping a literal
// "+" that url.ParseQuery would read as a space: base64 carries "+", and links
// often leave it unescaped.
func rawQueryValue(rawQuery, key string) string {
	for _, pair := range strings.Split(rawQuery, "&") {
		name, value, _ := strings.Cut(pair, "=")
		if name, err := url.PathUnescape(name); err != nil || name != key {
			continue
		}
		value, err := url.PathUnescape(value)
		if err != nil {
			return ""
		}
		return value
	}
	return ""
}
