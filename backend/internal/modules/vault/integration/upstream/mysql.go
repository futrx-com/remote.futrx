package upstream

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/go-mysql-org/go-mysql/mysql"
)

// acceptMySQL offers the container the ordinary classic protocol, with
// empty authentication data. Only compatible result framing is advertised.
// The server's challenge never reaches the client.
func acceptMySQL(client net.Conn, secret vault.Secret) (uint32, error) {
	flags := mysql.CLIENT_PROTOCOL_41 | mysql.CLIENT_SECURE_CONNECTION | mysql.CLIENT_PLUGIN_AUTH |
		mysql.CLIENT_CONNECT_WITH_DB | mysql.CLIENT_LONG_PASSWORD | mysql.CLIENT_LONG_FLAG |
		mysql.CLIENT_TRANSACTIONS | mysql.CLIENT_MULTI_RESULTS | mysql.CLIENT_PS_MULTI_RESULTS |
		mysql.CLIENT_FOUND_ROWS
	salt := rand.Text()[:20]
	greeting := append([]byte{mysql.ClassicProtocolVersion}, "8.0.0-Remote\x00"...)
	greeting = binary.LittleEndian.AppendUint32(greeting, 1)
	greeting = append(greeting, salt[:8]...)
	greeting = append(greeting, 0)
	greeting = binary.LittleEndian.AppendUint16(greeting, uint16(flags))
	greeting = append(greeting, 45) // utf8mb4_general_ci
	greeting = binary.LittleEndian.AppendUint16(greeting, mysql.SERVER_STATUS_AUTOCOMMIT)
	greeting = binary.LittleEndian.AppendUint16(greeting, uint16(flags>>16))
	greeting = append(greeting, 21)
	greeting = append(greeting, make([]byte, 10)...)
	greeting = append(greeting, salt[8:]...)
	greeting = append(greeting, "\x00"+mysql.AUTH_NATIVE_PASSWORD+"\x00"...)
	if err := writeMySQL(client, 0, greeting); err != nil {
		return 0, err
	}
	response, err := readMySQL(client, 1)
	if err != nil || len(response) < 34 {
		return 0, vault.ErrInvalidRequest
	}
	clientFlags := binary.LittleEndian.Uint32(response)
	required := mysql.CLIENT_PROTOCOL_41 | mysql.CLIENT_SECURE_CONNECTION
	if clientFlags&required != required || clientFlags&(mysql.CLIENT_SSL|mysql.CLIENT_COMPRESS) != 0 {
		return 0, vault.ErrInvalidRequest
	}
	user, data, ok := bytes.Cut(response[32:], []byte{0})
	if !ok || string(user) != secret.Username || len(data) == 0 || data[0] != 0 {
		return 0, vault.ErrAccess
	}
	// Some drivers set the initial database after the handshake. Always log
	// in with the saved database, even if the driver omitted it here.
	if clientFlags&mysql.CLIENT_CONNECT_WITH_DB != 0 {
		db, _, ok := bytes.Cut(data[1:], []byte{0})
		if !ok || string(db) != secret.Database {
			return 0, vault.ErrAccess
		}
	}
	return clientFlags & flags, nil
}

// loginMySQL requests TLS before sending any identity or authentication
// data. The classic protocol restarts packet sequencing for each command,
// so clients can communicate directly after a fresh local OK packet.
func loginMySQL(ctx context.Context, client, remote net.Conn, config *tls.Config, secret vault.Secret, value string, flags uint32) (net.Conn, error) {
	greeting, err := readMySQL(remote, 0)
	if err != nil || greeting[0] != mysql.ClassicProtocolVersion {
		return nil, vault.ErrUpstream
	}
	_, fields, ok := bytes.Cut(greeting[1:], []byte{0})
	// HandshakeV10: thread id, first 8 challenge bytes, protocol flags,
	// 10 reserved bytes, last 12 challenge bytes and the plugin name.
	if !ok || len(fields) < 45 || fields[12] != 0 || fields[20] != 21 || fields[43] != 0 {
		return nil, vault.ErrUpstream
	}
	offered := uint32(binary.LittleEndian.Uint16(fields[13:])) | uint32(binary.LittleEndian.Uint16(fields[18:]))<<16
	required := mysql.CLIENT_SSL | mysql.CLIENT_PROTOCOL_41 | mysql.CLIENT_SECURE_CONNECTION | mysql.CLIENT_PLUGIN_AUTH | mysql.CLIENT_CONNECT_WITH_DB
	if offered&required != required {
		return nil, vault.ErrUpstream
	}
	challenge := append(bytes.Clone(fields[4:12]), fields[31:43]...)
	plugin := string(bytes.TrimSuffix(fields[44:], []byte{0}))
	request := make([]byte, 32)
	binary.LittleEndian.PutUint32(request, required|(flags&offered))
	request[8] = 45
	if err := writeMySQL(remote, 1, request); err != nil {
		return nil, err
	}
	conn := tls.Client(remote, config)
	if err := conn.HandshakeContext(ctx); err != nil {
		return nil, err
	}
	auth, err := mysqlAuth(plugin, challenge, value)
	if err != nil || len(auth) > 250 {
		return nil, vault.ErrUpstream
	}
	request = append(request, secret.Username...)
	request = append(request, 0, byte(len(auth)))
	request = append(request, auth...)
	// The auth response is length-prefixed. The very next byte starts the database name.
	request = append(request, secret.Database+"\x00"+plugin+"\x00"...)
	if err := writeMySQL(conn, 2, request); err != nil {
		return nil, err
	}
	if err := finishMySQL(conn, plugin, value); err != nil {
		return nil, err
	}
	return conn, writeMySQL(client, 2, []byte{mysql.OK_HEADER, 0, 0, byte(mysql.SERVER_STATUS_AUTOCOMMIT), 0, 0, 0})
}

// finishMySQL handles one plugin switch and the fast or full caching_sha2
// flow on the verified TLS socket. No other authentication plugin is used.
func finishMySQL(conn *tls.Conn, plugin, value string) error {
	seq := byte(3)
	reply, err := readMySQL(conn, seq)
	if err != nil {
		return err
	}
	if reply[0] == mysql.EOF_HEADER {
		name, salt, ok := bytes.Cut(reply[1:], []byte{0})
		if !ok {
			return vault.ErrUpstream
		}
		plugin = string(name)
		auth, err := mysqlAuth(plugin, bytes.TrimSuffix(salt, []byte{0}), value)
		if err != nil {
			return err
		}
		if err := writeMySQL(conn, seq+1, auth); err != nil {
			return err
		}
		seq += 2
		reply, err = readMySQL(conn, seq)
		if err != nil {
			return err
		}
	}
	if len(reply) == 2 && reply[0] == mysql.MORE_DATE_HEADER && plugin == mysql.AUTH_CACHING_SHA2_PASSWORD {
		seq++
		switch reply[1] {
		case mysql.CACHE_SHA2_FAST_AUTH:
		case mysql.CACHE_SHA2_FULL_AUTH:
			if err := writeMySQL(conn, seq, []byte(value+"\x00")); err != nil {
				return err
			}
			seq++
		default:
			return vault.ErrUpstream
		}
		reply, err = readMySQL(conn, seq)
	}
	if err != nil || len(reply) < 7 || reply[0] != mysql.OK_HEADER {
		return vault.ErrUpstream
	}
	return nil
}

// mysqlAuth uses the driver's challenge responses only over verified TLS.
func mysqlAuth(plugin string, challenge []byte, value string) ([]byte, error) {
	if len(challenge) != 20 {
		return nil, vault.ErrUpstream
	}
	switch plugin {
	case mysql.AUTH_CACHING_SHA2_PASSWORD:
		return mysql.CalcCachingSha2Password(challenge, []byte(value)), nil
	case mysql.AUTH_NATIVE_PASSWORD:
		return mysql.CalcNativePassword(challenge, []byte(value)), nil
	case mysql.AUTH_SHA256_PASSWORD:
		return []byte(value + "\x00"), nil
	}
	return nil, vault.ErrUpstream
}

// readMySQL bounds handshake packets from both clients and untrusted hosts.
// Large payloads need no buffering once authentication is complete.
func readMySQL(conn net.Conn, sequence byte) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, err
	}
	size := int(header[0]) | int(header[1])<<8
	if header[3] != sequence || header[2] != 0 || size == 0 {
		return nil, vault.ErrInvalidRequest
	}
	data := make([]byte, size)
	_, err := io.ReadFull(conn, data)
	return data, err
}

// writeMySQL writes a single small handshake packet.
func writeMySQL(conn net.Conn, sequence byte, data []byte) error {
	if len(data) > 65535 {
		return vault.ErrInvalidRequest
	}
	_, err := conn.Write(append([]byte{byte(len(data)), byte(len(data) >> 8), 0, sequence}, data...))
	return err
}
