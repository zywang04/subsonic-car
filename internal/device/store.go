// Package device owns the local pairing challenge and persistent device sessions.
package device

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

const (
	CodeTTL = 5 * time.Minute
	IdleTTL = 30 * 24 * time.Hour
	MaxTTL  = 90 * 24 * time.Hour
)

var (
	ErrPair    = errors.New("invalid or expired pairing code")
	ErrLimited = errors.New("too many attempts")
	ErrSession = errors.New("inactive session")
	bucket     = []byte("sessions-v1")
)

type Device struct {
	ID       string    `json:"id"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
}

func (d Device) expired(now time.Time) bool {
	return !now.Before(d.Created.Add(MaxTTL)) || !now.Before(d.LastSeen.Add(IdleTTL))
}

// Only the keyed digest lives in memory. Restarting invalidates unspent codes.
type challenge struct {
	digest  []byte
	expires time.Time
	wrong   int
}

type Store struct {
	db  *bolt.DB
	now func() time.Time
	key [32]byte

	mu      sync.Mutex // serializes issue, consumption, and revoke-all
	pending challenge
	window  time.Time
	total   int
	peers   map[string]int
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("DATA_DIR must be a private directory (0700)")
	}
	s := &Store{now: time.Now}
	if _, err := rand.Read(s.key[:]); err != nil {
		return nil, err
	}
	s.db, err = bolt.Open(filepath.Join(dir, "sessions.db"), 0600, &bolt.Options{Timeout: 250 * time.Millisecond})
	if err != nil {
		return nil, err
	}
	err = s.db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(bucket)
		return err
	})
	if err != nil {
		s.db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ready() bool {
	return s.db.View(func(tx *bolt.Tx) error {
		if tx.Bucket(bucket) == nil {
			return errors.New("missing sessions bucket")
		}
		return nil
	}) == nil
}

func (s *Store) digest(code string) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte(code))
	return mac.Sum(nil)
}

func (s *Store) Issue() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(100000000))
		if err != nil {
			return "", err
		}
		code := fmt.Sprintf("%08d", n)
		digest := s.digest(code)
		if !hmac.Equal(digest, s.pending.digest) {
			s.pending = challenge{digest: digest, expires: s.now().Add(CodeTTL)}
			return code, nil
		}
	}
}

func (s *Store) Pair(code, peer string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	// Count even when no code exists. Check the global cap before adding peers.
	if s.peers == nil || !now.Before(s.window) {
		s.peers = make(map[string]int)
		s.total = 0
		s.window = now.Add(time.Minute)
	}
	if s.total >= 40 || s.peers[peer] >= 10 {
		return "", ErrLimited
	}
	s.total++
	s.peers[peer]++
	if !now.Before(s.pending.expires) || s.pending.wrong >= 5 {
		return "", ErrPair
	}
	if !hmac.Equal(s.digest(code), s.pending.digest) {
		s.pending.wrong++
		return "", ErrPair
	}

	var buf [40]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf[:32])
	d := Device{ID: hex.EncodeToString(buf[32:]), Created: now, LastSeen: now}
	key := sha256.Sum256([]byte(token))
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucket)
		if err := prune(b, now, ""); err != nil {
			return err
		}
		return put(b, key[:], d)
	})
	if err != nil {
		return "", err
	}
	s.pending = challenge{}
	return token, nil
}

func put(b *bolt.Bucket, key []byte, d Device) error {
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return b.Put(key, data)
}

func (s *Store) Check(token string) (Device, error) {
	if len(token) != 43 {
		return Device{}, ErrSession
	}
	key := sha256.Sum256([]byte(token))
	now := s.now().UTC()
	var d Device
	read := func(tx *bolt.Tx) error {
		v := tx.Bucket(bucket).Get(key[:])
		if v == nil {
			return ErrSession
		}
		if err := json.Unmarshal(v, &d); err != nil {
			return err
		}
		if d.expired(now) {
			return ErrSession
		}
		return nil
	}
	if err := s.db.View(read); err != nil {
		return Device{}, err
	}
	// Avoid a disk sync on every image or stream request. Recheck inside the
	// write transaction so a concurrent logout cannot resurrect a session.
	if now.Sub(d.LastSeen) >= time.Minute {
		err := s.db.Update(func(tx *bolt.Tx) error {
			if err := read(tx); err != nil {
				return err
			}
			if now.Sub(d.LastSeen) < time.Minute {
				return nil
			}
			d.LastSeen = now
			return put(tx.Bucket(bucket), key[:], d)
		})
		if err != nil {
			return Device{}, err
		}
	}
	return d, nil
}

func (s *Store) List() ([]Device, error) {
	now := s.now()
	devices := []Device{}
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(bucket).ForEach(func(_, v []byte) error {
			var d Device
			if err := json.Unmarshal(v, &d); err != nil {
				return err
			}
			if !d.expired(now) {
				devices = append(devices, d)
			}
			return nil
		})
	})
	return devices, err
}

func prune(b *bolt.Bucket, now time.Time, id string) error {
	var keys [][]byte
	err := b.ForEach(func(k, v []byte) error {
		var d Device
		if err := json.Unmarshal(v, &d); err != nil {
			return err
		}
		if d.expired(now) || id == d.ID || id == "all" {
			keys = append(keys, k)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err := b.Delete(k); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "all" {
		s.pending = challenge{}
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		return prune(tx.Bucket(bucket), s.now(), id)
	})
}
