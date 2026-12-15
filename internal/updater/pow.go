package updater

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/bits"
	"strconv"
)

// LeadingZeroBits 统计 SHA-256 摘要从高位起连续 0 比特数量。
func LeadingZeroBits(sum [32]byte) int {
	total := 0
	for _, b := range sum {
		if b == 0 {
			total += 8
			continue
		}
		total += bits.LeadingZeros8(b)
		break
	}
	return total
}

// VerifyPoW 校验 SHA256(nonce + ":" + asset + ":" + solution) 前 difficulty 位是否为 0。
func VerifyPoW(nonce, asset, solution string, difficulty int) bool {
	if difficulty <= 0 || difficulty > 32 {
		return false
	}
	if nonce == "" || asset == "" || solution == "" || len(solution) > 64 {
		return false
	}
	input := nonce + ":" + asset + ":" + solution
	sum := sha256.Sum256([]byte(input))
	return LeadingZeroBits(sum) >= difficulty
}

// SolvePoW 在本地求解指定难度的 PoW。
func SolvePoW(ctx context.Context, nonce, asset string, difficulty int) (string, error) {
	if difficulty <= 0 || difficulty > 32 {
		return "", fmt.Errorf("无效 PoW 难度: %d", difficulty)
	}
	if nonce == "" || asset == "" {
		return "", fmt.Errorf("nonce 与 asset 不能为空")
	}

	prefix := []byte(nonce + ":" + asset + ":")
	buf := make([]byte, len(prefix)+20)
	copy(buf, prefix)

	for counter := uint64(0); ; counter++ {
		if counter&0x3fff == 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			default:
			}
		}
		numBytes := strconv.AppendUint(buf[len(prefix):len(prefix)], counter, 10)
		fullLen := len(prefix) + len(numBytes)
		sum := sha256.Sum256(buf[:fullLen])
		top32 := binary.BigEndian.Uint32(sum[:4])
		if bits.LeadingZeros32(top32) >= difficulty {
			return string(numBytes), nil
		}
	}
}
