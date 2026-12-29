package subsonic

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

var (
	ErrSample = errors.New("unavailable sample or offset")
	ErrFLAC   = errors.New("expected MP3 but received FLAC")
	ErrOgg    = errors.New("expected MP3 but received Ogg")
)

type AudioRequest struct {
	ID, Marker     string
	Start          int
	Range, IfRange string
}

// One configured account. Keep only routing facts from the last few sample
// batches, never paths, titles or audio. No extra metadata round trip per play.
type sample struct {
	id       string
	duration int
	offset   bool
}

type sampleSet struct {
	sync.Mutex
	recent []sample
}

func routing(song Song, caps Capabilities) sample {
	// Direct MP3 may ignore timeOffset, even if that extension is supported.
	converted := song.Suffix == "flac" || song.Suffix == "ogg" || song.Suffix == "oga"
	return sample{song.ID, song.Duration, converted && caps.TranscodeOffset}
}

func (s *sampleSet) remember(report Report) {
	s.Lock()
	defer s.Unlock()
	for _, song := range report.Songs {
		s.recent = append(s.recent, routing(song, report.Capabilities))
	}
	if n := len(s.recent); n > 96 {
		s.recent = s.recent[n-96:]
	}
}

func (s *sampleSet) lookup(id string) (sample, bool) {
	s.Lock()
	defer s.Unlock()
	for i := len(s.recent) - 1; i >= 0; i-- {
		if s.recent[i].id == id {
			return s.recent[i], true
		}
	}
	return sample{}, false
}

// Stream uses form POST only. The caller owns cancellation, idle deadlines and
// closing Body. Never apply the short metadata timeout to the whole track.
func (c *Client) Stream(ctx context.Context, in AudioRequest) (*http.Response, error) {
	s, ok := c.samples.lookup(in.ID)
	if in.Marker != "" {
		s, ok = c.restore(in.ID, in.Marker)
	}
	if !ok || in.Start < 0 || in.Start >= s.duration || (in.Start > 0 && !s.offset) {
		return nil, ErrSample
	}
	params := url.Values{"id": {in.ID}, "format": {"mp3"}, "maxBitRate": {"128"}}
	if in.Start > 0 {
		params.Set("timeOffset", strconv.Itoa(in.Start))
	}
	req, err := c.request(ctx, "stream", params)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if in.Range != "" {
		req.Header.Set("Range", in.Range)
		if in.IfRange != "" {
			req.Header.Set("If-Range", in.IfRange)
		}
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	if !validAudio(res, in.Range, s.duration-in.Start) {
		res.Body.Close()
		return nil, streamFailure(res)
	}
	return res, nil
}

// Map only recognized media types and statuses. Never expose upstream headers,
// error documents, file names or credentials in a diagnostic.
func streamFailure(res *http.Response) error {
	switch res.StatusCode {
	case 401:
		return ErrAuth
	case 403:
		return ErrForbidden
	case 404:
		return ErrMissing
	case 429:
		return ErrLimited
	case 200, 206:
		kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
		switch kind {
		case "audio/flac", "audio/x-flac":
			return ErrFLAC
		case "audio/ogg", "application/ogg":
			return ErrOgg
		}
	}
	return ErrResponse
}

var contentRange = regexp.MustCompile(`^bytes ([0-9]+)-([0-9]+)/([0-9]+)$`)
var unsatisfiedRange = regexp.MustCompile(`^bytes \*/[0-9]+$`)

func validAudio(res *http.Response, requested string, seconds int) bool {
	cr := res.Header.Get("Content-Range")
	if res.StatusCode == 416 {
		return requested != "" && (cr == "" || unsatisfiedRange.MatchString(cr))
	}
	kind, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || (kind != "audio/mpeg" && kind != "audio/mp3") || res.ContentLength == 0 {
		return false
	}
	if enc := res.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
		return false
	}
	// Allow encoder padding and metadata, but not a full-size, high-rate file
	// or a full cached file returned for a substantially shorter offset request.
	limit := int64(seconds)*16000 + 65536
	checkPrefix := true
	if res.StatusCode == 206 {
		m := contentRange.FindStringSubmatch(cr)
		if m == nil || requested == "" {
			return false
		}
		start, e1 := strconv.ParseInt(m[1], 10, 64)
		end, e2 := strconv.ParseInt(m[2], 10, 64)
		total, e3 := strconv.ParseInt(m[3], 10, 64)
		if e1 != nil || e2 != nil || e3 != nil || start > end || end >= total || total > limit ||
			(res.ContentLength >= 0 && res.ContentLength != end-start+1) {
			return false
		}
		first, last, _ := strings.Cut(strings.TrimPrefix(requested, "bytes="), "-")
		if first == "" {
			suffix, err := strconv.ParseInt(last, 10, 64)
			if err != nil || start != max(0, total-suffix) || end != total-1 {
				return false
			}
		} else {
			from, err := strconv.ParseInt(first, 10, 64)
			if err != nil || from != start {
				return false
			}
			if last != "" {
				to, err := strconv.ParseInt(last, 10, 64)
				if err != nil || end > to {
					return false
				}
			}
		}
		limit = end - start + 1
		// A middle slice or tiny range probe need not start on a frame.
		checkPrefix = start == 0 && end >= 3
	} else if res.StatusCode != 200 || cr != "" || res.ContentLength > limit {
		return false
	}
	// A chunked response has no declared length. Enforce the same byte ceiling
	// during copying instead of buffering or guessing a Content-Length.
	if res.ContentLength < 0 {
		res.Body = &boundedStream{ReadCloser: res.Body, remaining: limit}
	}
	if !checkPrefix {
		return true
	}
	reader := bufio.NewReader(res.Body)
	prefix, err := reader.Peek(4)
	if err != nil || !mp3Prefix(prefix) {
		return false
	}
	res.Body = struct {
		io.Reader
		io.Closer
	}{reader, res.Body}
	return true
}

type boundedStream struct {
	io.ReadCloser
	remaining int64
}

func (b *boundedStream) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		var probe [1]byte
		n, err := b.ReadCloser.Read(probe[:])
		if n != 0 {
			return 0, ErrResponse
		}
		return 0, err
	}
	n, err := b.ReadCloser.Read(p[:min(int64(len(p)), b.remaining)])
	b.remaining -= int64(n)
	return n, err
}

// Reject common error documents and raw fallbacks even if mislabeled as MP3.
// This is a first-frame check, not a measurement of a VBR stream's average.
func mp3Prefix(b []byte) bool {
	if string(b[:3]) == "ID3" {
		return b[3] >= 2 && b[3] <= 4
	}
	if b[0] != 0xff || b[1]&0xe6 != 0xe2 || b[1]&0x18 == 8 || b[2]&12 == 12 {
		return false
	}
	index := b[2] >> 4
	if b[1]&0x18 == 0x18 {
		return index > 0 && index <= 9
	}
	return index > 0 && index <= 12
}
