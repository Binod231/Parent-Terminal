package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	magicHeader = "PTVAULT1"
	saltSize    = 16
	nonceSize   = 12
	keySize     = 32

	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 4
)

var (
	ErrInvalidVault   = errors.New("invalid vault file format")
	ErrWrongPassword  = errors.New("incorrect master password or corrupted vault")
	ErrServerNotFound = errors.New("server not found")
	ErrDuplicateName  = errors.New("server with this name already exists")
)

// Server represents a managed remote host in the local vault.
type Server struct {
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	AuthType   string `json:"auth_type"` // "password" or "key"
	Password   string `json:"password,omitempty"`
	KeyPath    string `json:"key_path,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	Group      string `json:"group,omitempty"`
}

// Vault holds the decrypted list of servers and its backing file path.
type Vault struct {
	Servers []Server `json:"servers"`
	path    string
	key     []byte
	salt    []byte
}

// DefaultPath returns the default encrypted vault path (~/.parent-terminal/vault.enc).
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return filepath.Join(home, ".parent-terminal", "vault.enc"), nil
}

// Exists reports whether a vault file exists at path.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Create initializes a new encrypted vault protected by masterPassword.
func Create(path, masterPassword string) (*Vault, error) {
	if masterPassword == "" {
		return nil, errors.New("master password cannot be empty")
	}
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generating salt: %w", err)
	}
	v := &Vault{
		Servers: []Server{},
		path:    path,
		key:     deriveKey(masterPassword, salt),
		salt:    salt,
	}
	if err := v.Save(); err != nil {
		return nil, err
	}
	return v, nil
}

// Open decrypts and loads an existing vault using masterPassword.
func Open(path, masterPassword string) (*Vault, error) {
	return openVault(path, func(salt []byte) ([]byte, error) {
		return deriveKey(masterPassword, salt), nil
	})
}

// OpenWithKey decrypts and loads an existing vault using a hex-encoded session key.
func OpenWithKey(path, keyHex string) (*Vault, error) {
	key, err := hex.DecodeString(strings.TrimSpace(keyHex))
	if err != nil || len(key) != keySize {
		return nil, ErrWrongPassword
	}
	return openVault(path, func(_ []byte) ([]byte, error) {
		return key, nil
	})
}

// KeyHex returns the hex-encoded vault encryption key for in-memory session caching.
func (v *Vault) KeyHex() string {
	return hex.EncodeToString(v.key)
}

func openVault(path string, keyFn func(salt []byte) ([]byte, error)) (*Vault, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading vault: %w", err)
	}
	minLen := len(magicHeader) + saltSize + nonceSize
	if len(data) < minLen || string(data[:len(magicHeader)]) != magicHeader {
		return nil, ErrInvalidVault
	}

	offset := len(magicHeader)
	salt := data[offset : offset+saltSize]
	offset += saltSize
	nonce := data[offset : offset+nonceSize]
	offset += nonceSize
	ciphertext := data[offset:]

	key, err := keyFn(salt)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(magicHeader))
	if err != nil {
		return nil, ErrWrongPassword
	}

	var v Vault
	if err := json.Unmarshal(plaintext, &v); err != nil {
		return nil, fmt.Errorf("decoding vault: %w", err)
	}
	v.path = path
	v.key = key
	v.salt = append([]byte(nil), salt...)
	return &v, nil
}

// Save encrypts and writes the vault atomically to disk.
func (v *Vault) Save() error {
	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		return fmt.Errorf("creating vault directory: %w", err)
	}
	plaintext, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encoding vault: %w", err)
	}

	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("generating nonce: %w", err)
	}

	block, err := aes.NewCipher(v.key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, []byte(magicHeader))

	var buf bytes.Buffer
	buf.WriteString(magicHeader)
	buf.Write(v.salt)
	buf.Write(nonce)
	buf.Write(ciphertext)

	tmpPath := v.path + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("writing vault: %w", err)
	}
	return os.Rename(tmpPath, v.path)
}

func normalizeServer(s Server) (Server, error) {
	s.Name = strings.TrimSpace(s.Name)
	s.Host = strings.TrimSpace(s.Host)
	s.User = strings.TrimSpace(s.User)
	s.Group = strings.TrimSpace(s.Group)
	if s.Name == "" || s.Host == "" || s.User == "" {
		return s, errors.New("name, host, and user are required")
	}
	if s.Port == 0 {
		s.Port = 22
	}
	if s.Group == "" {
		s.Group = "default"
	}
	if s.AuthType == "" {
		if s.KeyPath != "" {
			s.AuthType = "key"
		} else {
			s.AuthType = "password"
		}
	}
	return s, nil
}

// AddServer adds a server to the vault and persists it.
func (v *Vault) AddServer(s Server) error {
	s, err := normalizeServer(s)
	if err != nil {
		return err
	}
	for _, existing := range v.Servers {
		if strings.EqualFold(existing.Name, s.Name) {
			return ErrDuplicateName
		}
	}
	v.Servers = append(v.Servers, s)
	return v.Save()
}

// UpsertServer adds a new server or updates an existing server (matched by name)
// when any field has changed. Returns (added, updated, err).
func (v *Vault) UpsertServer(s Server) (added bool, updated bool, err error) {
	s, err = normalizeServer(s)
	if err != nil {
		return false, false, err
	}
	for i, existing := range v.Servers {
		if strings.EqualFold(existing.Name, s.Name) {
			if existing == s {
				return false, false, nil
			}
			v.Servers[i] = s
			return false, true, v.Save()
		}
	}
	v.Servers = append(v.Servers, s)
	return true, false, v.Save()
}

// RemoveServer deletes a server by name and persists the vault.
func (v *Vault) RemoveServer(name string) error {
	for i, s := range v.Servers {
		if strings.EqualFold(s.Name, name) {
			v.Servers = append(v.Servers[:i], v.Servers[i+1:]...)
			return v.Save()
		}
	}
	return ErrServerNotFound
}

// GetServer looks up a server by exact name or 1-based index string.
func (v *Vault) GetServer(ref string) (Server, error) {
	ref = strings.TrimSpace(ref)
	if idx, err := strconv.Atoi(ref); err == nil {
		if idx >= 1 && idx <= len(v.Servers) {
			return v.Servers[idx-1], nil
		}
	}
	for _, s := range v.Servers {
		if strings.EqualFold(s.Name, ref) {
			return s, nil
		}
	}
	return Server{}, ErrServerNotFound
}

// Filter returns servers matching target ("all", "@group", or comma-separated names/@groups).
func (v *Vault) Filter(target string) []Server {
	target = strings.TrimSpace(target)
	if target == "" || strings.EqualFold(target, "all") {
		out := make([]Server, len(v.Servers))
		copy(out, v.Servers)
		return out
	}

	parts := strings.Split(target, ",")
	seen := make(map[string]bool)
	var out []Server

	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "@") {
			grp := strings.TrimPrefix(p, "@")
			for _, s := range v.Servers {
				if strings.EqualFold(s.Group, grp) && !seen[s.Name] {
					seen[s.Name] = true
					out = append(out, s)
				}
			}
			continue
		}
		for _, s := range v.Servers {
			if (strings.EqualFold(s.Name, p) || strings.EqualFold(s.Group, p)) && !seen[s.Name] {
				seen[s.Name] = true
				out = append(out, s)
			}
		}
	}
	return out
}

// ImportCSV bulk-imports or updates servers from a CSV file.
// Expected columns: name,host,port,user,auth_type,secret,group
// (header row optional; secret is password for auth_type=password or key_path for auth_type=key).
func (v *Vault) ImportCSV(csvPath string) (added int, updated int, skipped int, err error) {
	f, err := os.Open(csvPath)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("opening csv: %w", err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, 0, 0, fmt.Errorf("reading csv: %w", err)
	}

	for i, row := range records {
		if len(row) < 2 {
			continue
		}
		if i == 0 && strings.EqualFold(strings.TrimSpace(row[0]), "name") {
			continue
		}
		col := func(idx int) string {
			if idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
			return ""
		}

		port := 22
		if pStr := col(2); pStr != "" {
			if p, convErr := strconv.Atoi(pStr); convErr == nil && p > 0 {
				port = p
			}
		}

		user := col(3)
		if user == "" {
			user = "root"
		}
		authType := strings.ToLower(col(4))
		secret := col(5)
		group := col(6)
		if group == "" {
			group = "default"
		}

		s := Server{
			Name:     col(0),
			Host:     col(1),
			Port:     port,
			User:     user,
			AuthType: authType,
			Group:    group,
		}
		if authType == "key" {
			s.KeyPath = secret
		} else {
			s.AuthType = "password"
			s.Password = secret
		}

		isAdded, isUpdated, err := v.UpsertServer(s)
		if err != nil {
			skipped++
			continue
		}
		switch {
		case isAdded:
			added++
		case isUpdated:
			updated++
		default:
			skipped++
		}
	}
	return added, updated, skipped, nil
}

func deriveKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, keySize)
}

