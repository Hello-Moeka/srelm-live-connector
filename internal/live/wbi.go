package live

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

var mixinKeyEncTab = [...]int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35,
	27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13,
	37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 60, 51, 30, 4,
	22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11, 36, 20, 34, 44, 52,
}

func BuildMixinKey(imgURL, subURL string) (string, error) {
	imgKey, err := wbiImageKey(imgURL)
	if err != nil {
		return "", fmt.Errorf("Wbi 图片密钥无效")
	}
	subKey, err := wbiImageKey(subURL)
	if err != nil {
		return "", fmt.Errorf("Wbi 子密钥无效")
	}
	source := imgKey + subKey
	if len(source) != 64 {
		return "", fmt.Errorf("Wbi 密钥长度无效")
	}
	ordered := make([]byte, len(mixinKeyEncTab))
	for index, sourceIndex := range mixinKeyEncTab {
		if sourceIndex < 0 || sourceIndex >= len(source) {
			return "", fmt.Errorf("Wbi 索引无效")
		}
		ordered[index] = source[sourceIndex]
	}
	return string(ordered[:32]), nil
}

func SignWbi(params url.Values, mixinKey string, wts int64) (url.Values, error) {
	if len(mixinKey) != 32 {
		return nil, fmt.Errorf("Wbi mixin key 无效")
	}
	if wts <= 0 {
		return nil, fmt.Errorf("Wbi 时间戳无效")
	}
	signed := cloneValues(params)
	signed.Set("wts", strconv.FormatInt(wts, 10))
	canonical := signed.Encode()
	canonical = strings.NewReplacer("!", "", "'", "", "(", "", ")", "", "*", "").Replace(canonical)
	sum := md5.Sum([]byte(canonical + mixinKey))
	signed.Set("w_rid", hex.EncodeToString(sum[:]))
	return signed, nil
}

func wbiImageKey(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	filename := path.Base(parsed.Path)
	key := strings.TrimSuffix(filename, path.Ext(filename))
	if len(key) != 32 {
		return "", fmt.Errorf("密钥长度无效")
	}
	if _, err := hex.DecodeString(key); err != nil {
		return "", fmt.Errorf("密钥不是十六进制")
	}
	return key, nil
}

func cloneValues(values url.Values) url.Values {
	cloned := make(url.Values, len(values)+2)
	for key, entries := range values {
		cloned[key] = append([]string(nil), entries...)
	}
	return cloned
}
