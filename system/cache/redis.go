package cache

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RedisOptions configures the Redis cache store.
type RedisOptions struct {
	Addr     string
	Password string
	DB       int
}

// RedisStore is a small RESP client backed cache. It does not require a
// third-party Redis dependency.
type RedisStore struct {
	mu      sync.Mutex
	options RedisOptions
	prefix  string
}

// NewRedisStore creates a Redis cache store.
func NewRedisStore(options RedisOptions, prefix ...string) *RedisStore {
	if options.Addr == "" {
		options.Addr = "127.0.0.1:6379"
	}
	store := &RedisStore{options: options}
	if len(prefix) > 0 {
		store.prefix = prefix[0]
	}
	return store
}

func (s *RedisStore) do(args ...string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	conn, err := net.DialTimeout("tcp", s.options.Addr, 3*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReader(conn)

	if s.options.Password != "" {
		if err := writeCommand(conn, "AUTH", s.options.Password); err != nil {
			return nil, err
		}
		if _, err := readReply(reader); err != nil {
			return nil, err
		}
	}
	if s.options.DB != 0 {
		if err := writeCommand(conn, "SELECT", strconv.Itoa(s.options.DB)); err != nil {
			return nil, err
		}
		if _, err := readReply(reader); err != nil {
			return nil, err
		}
	}
	if err := writeCommand(conn, args...); err != nil {
		return nil, err
	}
	return readReply(reader)
}

func writeCommand(conn net.Conn, args ...string) error {
	var builder strings.Builder
	builder.WriteString("*" + strconv.Itoa(len(args)) + "\r\n")
	for _, argument := range args {
		builder.WriteString("$" + strconv.Itoa(len(argument)) + "\r\n")
		builder.WriteString(argument + "\r\n")
	}
	_, err := conn.Write([]byte(builder.String()))
	return err
}

func readReply(reader *bufio.Reader) (any, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return nil, errors.New("empty redis reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, errors.New(line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		length, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if length < 0 {
			return nil, nil
		}
		buffer := make([]byte, length+2)
		if _, err := ioReadFull(reader, buffer); err != nil {
			return nil, err
		}
		return string(buffer[:length]), nil
	case '*':
		count, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if count < 0 {
			return nil, nil
		}
		items := make([]any, 0, count)
		for index := 0; index < count; index++ {
			item, err := readReply(reader)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	}
	return nil, fmt.Errorf("unsupported redis reply %q", line)
}

func ioReadFull(reader *bufio.Reader, buffer []byte) (int, error) {
	total := 0
	for total < len(buffer) {
		read, err := reader.Read(buffer[total:])
		total += read
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (s *RedisStore) Get(key string) (any, bool) {
	reply, err := s.do("GET", key)
	if err != nil {
		return nil, false
	}
	value, ok := reply.(string)
	if !ok {
		return nil, false
	}
	var decoded any
	if err := jsonUnmarshal([]byte(value), &decoded); err != nil {
		return value, true
	}
	return decoded, true
}

func (s *RedisStore) Put(key string, value any, ttl time.Duration) bool {
	payload, err := jsonMarshal(value)
	if err != nil {
		return false
	}
	args := []string{"SET", key, string(payload)}
	if ttl > 0 {
		args = append(args, "PX", strconv.FormatInt(ttl.Milliseconds(), 10))
	}
	_, err = s.do(args...)
	return err == nil
}

func (s *RedisStore) Forever(key string, value any) bool { return s.Put(key, value, 0) }

func (s *RedisStore) Has(key string) bool {
	reply, err := s.do("EXISTS", key)
	if err != nil {
		return false
	}
	count, _ := reply.(int64)
	return count > 0
}

func (s *RedisStore) Forget(key string) bool {
	_, err := s.do("DEL", key)
	return err == nil
}

func (s *RedisStore) Flush() bool {
	if s.prefix == "" {
		_, err := s.do("FLUSHDB")
		return err == nil
	}
	cursor := "0"
	for {
		reply, err := s.do("SCAN", cursor, "MATCH", s.prefix+":*", "COUNT", "200")
		if err != nil {
			return false
		}
		items, ok := reply.([]any)
		if !ok || len(items) < 2 {
			return false
		}
		cursor, _ = items[0].(string)
		keys, _ := items[1].([]any)
		if len(keys) > 0 {
			args := []string{"DEL"}
			for _, key := range keys {
				if text, ok := key.(string); ok {
					args = append(args, text)
				}
			}
			if len(args) > 1 {
				if _, err := s.do(args...); err != nil {
					return false
				}
			}
		}
		if cursor == "0" {
			break
		}
	}
	return true
}

func (s *RedisStore) Increment(key string, amount int64) (int64, bool) {
	reply, err := s.do("INCRBY", key, strconv.FormatInt(amount, 10))
	if err != nil {
		return 0, false
	}
	value, ok := reply.(int64)
	return value, ok
}

func (s *RedisStore) Remember(key string, ttl time.Duration, callback func() (any, error)) (any, error) {
	if value, ok := s.Get(key); ok {
		return value, nil
	}
	value, err := callback()
	if err != nil {
		return nil, err
	}
	s.Put(key, value, ttl)
	return value, nil
}

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
