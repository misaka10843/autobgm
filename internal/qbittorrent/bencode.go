package qbittorrent

import (
	"bytes"
	"crypto/sha1"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var magnetBTIHRe = regexp.MustCompile(`(?i)xt=urn:btih:([0-9a-f]{40}|[a-z2-7]{32})`)

func TorrentInfoHash(data []byte) (string, error) {
	if len(data) == 0 || data[0] != 'd' {
		return "", errors.New("bencode: top-level element is not a dictionary")
	}

	i := 1
	for i < len(data) && data[i] != 'e' {
		key, next, err := readBencodeBytes(data, i)
		if err != nil {
			return "", fmt.Errorf("bencode: read dictionary key: %w", err)
		}
		valStart := next
		valEnd, err := skipBencode(data, valStart)
		if err != nil {
			return "", fmt.Errorf("bencode: skip value for key %q: %w", key, err)
		}
		if bytes.Equal(key, []byte("info")) {
			if data[valStart] != 'd' {
				return "", errors.New("bencode: info value is not a dictionary")
			}
			sum := sha1.Sum(data[valStart:valEnd])
			return hex.EncodeToString(sum[:]), nil
		}
		i = valEnd
	}

	if i >= len(data) {
		return "", errors.New("bencode: unexpected end of dictionary")
	}
	return "", errors.New("bencode: info dictionary not found")
}

func readBencodeBytes(data []byte, i int) ([]byte, int, error) {
	if i >= len(data) {
		return nil, 0, errors.New("unexpected EOF")
	}
	colon := bytes.IndexByte(data[i:], ':')
	if colon <= 0 {
		return nil, 0, errors.New("invalid byte string length prefix")
	}
	n, err := strconv.Atoi(string(data[i : i+colon]))
	if err != nil || n < 0 {
		return nil, 0, errors.New("invalid byte string length")
	}
	start := i + colon + 1
	end := start + n
	if end > len(data) {
		return nil, 0, errors.New("byte string exceeds input length")
	}
	return data[start:end], end, nil
}

func skipBencode(data []byte, i int) (int, error) {
	if i >= len(data) {
		return 0, errors.New("unexpected EOF")
	}
	switch data[i] {
	case 'i':
		end := bytes.IndexByte(data[i+1:], 'e')
		if end <= 0 {
			return 0, errors.New("unterminated integer")
		}
		return i + 1 + end + 1, nil
	case 'l':
		i++
		for i < len(data) && data[i] != 'e' {
			var err error
			i, err = skipBencode(data, i)
			if err != nil {
				return 0, err
			}
		}
		if i >= len(data) {
			return 0, errors.New("unterminated list")
		}
		return i + 1, nil
	case 'd':
		i++
		for i < len(data) && data[i] != 'e' {
			var err error
			_, i, err = readBencodeBytes(data, i)
			if err != nil {
				return 0, err
			}
			i, err = skipBencode(data, i)
			if err != nil {
				return 0, err
			}
		}
		if i >= len(data) {
			return 0, errors.New("unterminated dictionary")
		}
		return i + 1, nil
	default:
		_, next, err := readBencodeBytes(data, i)
		return next, err
	}
}

func MagnetInfoHash(rawURL string) string {
	m := magnetBTIHRe.FindStringSubmatch(rawURL)
	if len(m) < 2 {
		return ""
	}
	btih := m[1]
	if len(btih) == 32 {
		decoded, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(btih))
		if err != nil {
			return ""
		}
		return hex.EncodeToString(decoded)
	}
	return strings.ToLower(btih)
}
