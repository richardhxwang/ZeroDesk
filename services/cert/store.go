package main

import (
	"encoding/json"
	"errors"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Device is everything the service keeps about one device. There is no
// user information: only the random id, a hash of its secret, times, and
// the DNS records it owns.
type Device struct {
	ID           string    `json:"id"`
	SecretSHA256 string    `json:"secret_sha256"` // hex SHA-256 of the bearer secret
	Created      time.Time `json:"created"`
	LastSeen     time.Time `json:"last_seen"`
	LastCert     time.Time `json:"last_cert,omitempty"` // when the newest certificate was issued
	NotAfter     time.Time `json:"not_after,omitempty"` // expiry of the newest certificate
	// The CA directory that issued the certificate LastCert and NotAfter
	// describe. Empty for records written before it was kept.
	LastCertCA string   `json:"last_cert_ca,omitempty"`
	Records    []Record `json:"records,omitempty"` // A/AAAA records last written for this device
	// The newest chain the CA returned (public, like every certificate in
	// the CT logs) and the CA directory it came from. It is handed out
	// again when the same key asks for the same names, so a response lost
	// on the way does not lock the device out for 7 days. No private key
	// is ever stored.
	Chain   string `json:"chain,omitempty"`
	ChainCA string `json:"chain_ca,omitempty"`
}

var errNotFound = errors.New("not found")

var devicesBucket = []byte("devices")

// Store keeps devices in a bbolt file in the data directory.
type Store struct {
	db *bolt.DB
}

func openStore(path string) (*Store, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, err
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(devicesBucket)
		return err
	}); err != nil {
		db.Close()
		return nil, err
	}
	st := &Store{db: db}
	if err := st.ensureVaultBuckets(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Get returns the device with id, or errNotFound.
func (s *Store) Get(id string) (Device, error) {
	var d Device
	err := s.db.View(func(tx *bolt.Tx) error {
		v := tx.Bucket(devicesBucket).Get([]byte(id))
		if v == nil {
			return errNotFound
		}
		return json.Unmarshal(v, &d)
	})
	return d, err
}

// Create stores a new device; it fails if the id is already taken.
func (s *Store) Create(d Device) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(devicesBucket)
		if b.Get([]byte(d.ID)) != nil {
			return errIDTaken
		}
		v, err := json.Marshal(d)
		if err != nil {
			return err
		}
		return b.Put([]byte(d.ID), v)
	})
}

var errIDTaken = errors.New("id taken")

// Update applies fn to the stored device and saves the result.
func (s *Store) Update(id string, fn func(*Device)) (Device, error) {
	var d Device
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(devicesBucket)
		v := b.Get([]byte(id))
		if v == nil {
			return errNotFound
		}
		if err := json.Unmarshal(v, &d); err != nil {
			return err
		}
		fn(&d)
		out, err := json.Marshal(d)
		if err != nil {
			return err
		}
		return b.Put([]byte(id), out)
	})
	return d, err
}

// Delete removes a device; deleting a missing device is not an error.
func (s *Store) Delete(id string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(devicesBucket).Delete([]byte(id))
	})
}

// IdleSince returns the ids of devices last seen before t.
func (s *Store) IdleSince(t time.Time) ([]string, error) {
	var ids []string
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(devicesBucket).ForEach(func(k, v []byte) error {
			var d Device
			if err := json.Unmarshal(v, &d); err != nil {
				return err
			}
			if d.LastSeen.Before(t) {
				ids = append(ids, string(k))
			}
			return nil
		})
	})
	return ids, err
}

// Count returns the number of stored devices.
func (s *Store) Count() (int, error) {
	n := 0
	err := s.db.View(func(tx *bolt.Tx) error {
		n = tx.Bucket(devicesBucket).Stats().KeyN
		return nil
	})
	return n, err
}
