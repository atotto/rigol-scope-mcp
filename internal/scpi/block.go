package scpi

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
)

// readBlock reads an IEEE 488.2 definite-length block from r.
// Format: #N<L_digits><payload>\n
//   - Byte 0: '#'
//   - Byte 1: N (ASCII digit — number of digits in the length field)
//   - Bytes 2..2+N: decimal length L
//   - Bytes 2+N..2+N+L: payload
//   - Byte 2+N+L: trailing '\n'
//
// We never read to line termination because PNG payloads contain 0x0A bytes.
func readBlock(r *bufio.Reader) ([]byte, error) {
	// Read '#'
	hash, err := r.ReadByte()
	if err != nil {
		return nil, fmt.Errorf("scpi block: reading '#': %w", err)
	}
	if hash != '#' {
		return nil, fmt.Errorf("scpi block: expected '#', got %q", hash)
	}

	// Read N (number of length digits)
	nByte, err := r.ReadByte()
	if err != nil {
		return nil, fmt.Errorf("scpi block: reading N: %w", err)
	}
	n := int(nByte - '0')
	if n < 1 || n > 9 {
		return nil, fmt.Errorf("scpi block: invalid N=%d", n)
	}

	// Read the L-digit length string
	lenBuf := make([]byte, n)
	if _, err := io.ReadFull(r, lenBuf); err != nil {
		return nil, fmt.Errorf("scpi block: reading length field: %w", err)
	}
	dataLen, err := strconv.Atoi(string(lenBuf))
	if err != nil {
		return nil, fmt.Errorf("scpi block: parsing length %q: %w", lenBuf, err)
	}

	// Read exactly dataLen bytes of payload
	payload := make([]byte, dataLen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, fmt.Errorf("scpi block: reading payload (%d bytes): %w", dataLen, err)
	}

	// Read and verify the trailing '\n'
	trail, err := r.ReadByte()
	if err != nil {
		return nil, fmt.Errorf("scpi block: reading trailing newline: %w", err)
	}
	if trail != '\n' {
		return nil, fmt.Errorf("scpi block: expected trailing '\\n', got %q", trail)
	}

	return payload, nil
}
