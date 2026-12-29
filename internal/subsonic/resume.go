package subsonic

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// These tags are not session credentials. They bind cached routing facts to
// the configured library so a restart need not trust a browser-supplied duration
// or re-fetch the entire queue. Every playback still requires a device cookie.
func (c *Client) tag(label string, fields ...string) string {
	m := hmac.New(sha256.New, []byte(c.key))
	for _, field := range append([]string{"sc-v1", label, c.base}, fields...) {
		m.Write([]byte(strconv.Itoa(len(field)) + ":" + field))
	}
	return hex.EncodeToString(m.Sum(nil)[:16])
}

func (c *Client) LibraryID() string { return c.tag("library") }

func (c *Client) marker(s sample) string {
	facts := strconv.Itoa(s.duration) + "." + strconv.FormatBool(s.offset)
	return facts + "." + c.tag("sample", s.id, facts)
}

func (c *Client) restore(id, marker string) (sample, bool) {
	fields := strings.Split(marker, ".")
	if len(fields) != 3 {
		return sample{}, false
	}
	duration, err := strconv.Atoi(fields[0])
	if err != nil || duration < 1 {
		return sample{}, false
	}
	s := sample{id, duration, fields[1] == "true"}
	return s, hmac.Equal([]byte(marker), []byte(c.marker(s)))
}
