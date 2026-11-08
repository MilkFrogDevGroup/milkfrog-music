package unlock

import "math/big"

// Kuwo's mobile API takes its query encrypted with a DES of its own: the
// standard rounds, with tables and a key of its own ("ylzsxkwm"). The
// tables below are UnblockNeteaseMusic's port of KuwoDES.java (GPL-3.0),
// which this app's licence, AGPL-3.0, allows.

var kuwoKey = []byte("ylzsxkwm")

var (
	kuwoMask []*big.Int
	kuwoIP   = []int{57, 49, 41, 33, 25, 17, 9, 1, 59, 51, 43, 35, 27, 19, 11, 3, 61, 53, 45, 37, 29, 21, 13, 5, 63, 55, 47, 39, 31, 23, 15, 7,
		56, 48, 40, 32, 24, 16, 8, 0, 58, 50, 42, 34, 26, 18, 10, 2, 60, 52, 44, 36, 28, 20, 12, 4, 62, 54, 46, 38, 30, 22, 14, 6}
	kuwoE = []int{31, 0, 1, 2, 3, 4, -1, -1, 3, 4, 5, 6, 7, 8, -1, -1, 7, 8, 9, 10, 11, 12, -1, -1, 11, 12, 13, 14, 15, 16, -1, -1, 15, 16, 17,
		18, 19, 20, -1, -1, 19, 20, 21, 22, 23, 24, -1, -1, 23, 24, 25, 26, 27, 28, -1, -1, 27, 28, 29, 30, 31, 30, -1, -1}
	kuwoSBox = [][]int{
		{14, 4, 3, 15, 2, 13, 5, 3, 13, 14, 6, 9, 11, 2, 0, 5, 4, 1, 10, 12, 15, 6, 9, 10, 1, 8, 12, 7, 8, 11, 7, 0, 0, 15, 10, 5, 14, 4, 9, 10, 7, 8, 12, 3, 13, 1, 3, 6, 15, 12, 6, 11, 2, 9, 5, 0, 4, 2, 11, 14, 1, 7, 8, 13},
		{15, 0, 9, 5, 6, 10, 12, 9, 8, 7, 2, 12, 3, 13, 5, 2, 1, 14, 7, 8, 11, 4, 0, 3, 14, 11, 13, 6, 4, 1, 10, 15, 3, 13, 12, 11, 15, 3, 6, 0, 4, 10, 1, 7, 8, 4, 11, 14, 13, 8, 0, 6, 2, 15, 9, 5, 7, 1, 10, 12, 14, 2, 5, 9},
		{10, 13, 1, 11, 6, 8, 11, 5, 9, 4, 12, 2, 15, 3, 2, 14, 0, 6, 13, 1, 3, 15, 4, 10, 14, 9, 7, 12, 5, 0, 8, 7, 13, 1, 2, 4, 3, 6, 12, 11, 0, 13, 5, 14, 6, 8, 15, 2, 7, 10, 8, 15, 4, 9, 11, 5, 9, 0, 14, 3, 10, 7, 1, 12},
		{7, 10, 1, 15, 0, 12, 11, 5, 14, 9, 8, 3, 9, 7, 4, 8, 13, 6, 2, 1, 6, 11, 12, 2, 3, 0, 5, 14, 10, 13, 15, 4, 13, 3, 4, 9, 6, 10, 1, 12, 11, 0, 2, 5, 0, 13, 14, 2, 8, 15, 7, 4, 15, 1, 10, 7, 5, 6, 12, 11, 3, 8, 9, 14},
		{2, 4, 8, 15, 7, 10, 13, 6, 4, 1, 3, 12, 11, 7, 14, 0, 12, 2, 5, 9, 10, 13, 0, 3, 1, 11, 15, 5, 6, 8, 9, 14, 14, 11, 5, 6, 4, 1, 3, 10, 2, 12, 15, 0, 13, 2, 8, 5, 11, 8, 0, 15, 7, 14, 9, 4, 12, 7, 10, 9, 1, 13, 6, 3},
		{12, 9, 0, 7, 9, 2, 14, 1, 10, 15, 3, 4, 6, 12, 5, 11, 1, 14, 13, 0, 2, 8, 7, 13, 15, 5, 4, 10, 8, 3, 11, 6, 10, 4, 6, 11, 7, 9, 0, 6, 4, 2, 13, 1, 9, 15, 3, 8, 15, 3, 1, 14, 12, 5, 11, 0, 2, 12, 14, 7, 5, 10, 8, 13},
		{4, 1, 3, 10, 15, 12, 5, 0, 2, 11, 9, 6, 8, 7, 6, 9, 11, 4, 12, 15, 0, 3, 10, 5, 14, 13, 7, 8, 13, 14, 1, 2, 13, 6, 14, 9, 4, 1, 2, 14, 11, 13, 5, 0, 1, 10, 8, 3, 0, 11, 3, 5, 9, 4, 15, 2, 7, 8, 12, 15, 10, 7, 6, 12},
		{13, 7, 10, 0, 6, 9, 5, 15, 8, 4, 3, 10, 11, 14, 12, 5, 2, 11, 9, 6, 15, 12, 0, 3, 4, 1, 14, 13, 1, 2, 7, 8, 1, 2, 12, 15, 10, 4, 0, 3, 13, 14, 6, 9, 7, 8, 9, 6, 15, 1, 5, 12, 3, 10, 14, 5, 8, 7, 11, 0, 4, 13, 2, 11}}
	kuwoP      = []int{15, 6, 19, 20, 28, 11, 27, 16, 0, 14, 22, 25, 4, 17, 30, 9, 1, 7, 23, 13, 31, 26, 2, 8, 18, 12, 29, 5, 21, 10, 3, 24}
	kuwoIP1    = []int{39, 7, 47, 15, 55, 23, 63, 31, 38, 6, 46, 14, 54, 22, 62, 30, 37, 5, 45, 13, 53, 21, 61, 29, 36, 4, 44, 12, 52, 20, 60, 28, 35, 3, 43, 11, 51, 19, 59, 27, 34, 2, 42, 10, 50, 18, 58, 26, 33, 1, 41, 9, 49, 17, 57, 25, 32, 0, 40, 8, 48, 16, 56, 24}
	kuwoPC1    = []int{56, 48, 40, 32, 24, 16, 8, 0, 57, 49, 41, 33, 25, 17, 9, 1, 58, 50, 42, 34, 26, 18, 10, 2, 59, 51, 43, 35, 62, 54, 46, 38, 30, 22, 14, 6, 61, 53, 45, 37, 29, 21, 13, 5, 60, 52, 44, 36, 28, 20, 12, 4, 27, 19, 11, 3}
	kuwoPC2    = []int{13, 16, 10, 23, 0, 4, -1, -1, 2, 27, 14, 5, 20, 9, -1, -1, 22, 18, 11, 3, 25, 7, -1, -1, 15, 6, 26, 19, 12, 1, -1, -1, 40, 51, 30, 36, 46, 54, -1, -1, 29, 39, 50, 44, 32, 47, -1, -1, 43, 48, 38, 55, 33, 52, -1, -1, 45, 41, 49, 35, 28, 31, -1, -1}
	kuwoLs     = []int{1, 1, 2, 2, 2, 2, 2, 2, 1, 2, 2, 2, 2, 2, 2, 1}
	kuwoLsMask = []uint64{0, 0x100001, 0x300003}
)

func init() {
	kuwoMask = make([]*big.Int, 64)
	for i := range kuwoMask {
		n := new(big.Int).SetUint64(1 << uint(i))
		if i == 63 {
			n.Neg(n)
		}
		kuwoMask[i] = n
	}
}

// kuwoBitTransform moves the bits of bts at the positions in array to
// those of its place in the result.
func kuwoBitTransform(array []int, n int, bts *big.Int) *big.Int {
	dest := new(big.Int)
	for i := 0; i < n; i++ {
		if array[i] >= 0 && new(big.Int).And(bts, kuwoMask[array[i]]).Uint64() != 0 {
			dest.Or(dest, kuwoMask[i])
		}
	}
	return dest
}

func kuwoSubKeys(key *big.Int, sub []*big.Int) {
	temp := kuwoBitTransform(kuwoPC1, 56, key)
	for j := 0; j < 16; j++ {
		mask := new(big.Int).SetUint64(kuwoLsMask[kuwoLs[j]])
		left := new(big.Int).And(temp, mask)
		left.Lsh(left, uint(28-kuwoLs[j]))
		right := new(big.Int).And(temp, new(big.Int).Not(mask))
		right.Rsh(right, uint(kuwoLs[j]))
		temp = new(big.Int).Or(left, right)
		sub[j] = kuwoBitTransform(kuwoPC2, 64, temp)
	}
}

func kuwoDes64(sub []*big.Int, data *big.Int) *big.Int {
	out := kuwoBitTransform(kuwoIP, 64, data)
	lo := new(big.Int).And(out, new(big.Int).SetUint64(0xffffffff))
	hi := new(big.Int).Rsh(new(big.Int).And(out, new(big.Int).SetInt64(-4294967296)), 32)
	for i := 0; i < 16; i++ {
		r := kuwoBitTransform(kuwoE, 64, hi)
		r.Xor(r, sub[i])
		s := new(big.Int)
		for k := 7; k >= 0; k-- {
			idx := new(big.Int).Rsh(r, uint(k*8))
			idx.And(idx, new(big.Int).SetUint64(0xff))
			s.Lsh(s, 4)
			s.Or(s, new(big.Int).SetInt64(int64(kuwoSBox[k][idx.Uint64()])))
		}
		r = kuwoBitTransform(kuwoP, 32, s)
		lo, hi = hi, new(big.Int).Xor(lo, r)
	}
	out = new(big.Int).Lsh(lo, 32)
	out.And(out, new(big.Int).SetInt64(-4294967296))
	out.Or(out, new(big.Int).And(hi, new(big.Int).SetUint64(0xffffffff)))
	return kuwoBitTransform(kuwoIP1, 64, out)
}

// kuwoEncrypt encrypts src as Kuwo's mobile API takes it: 8 bytes a block,
// the last one padded with zeros.
func kuwoEncrypt(src []byte) []byte {
	key := new(big.Int)
	for i := 0; i < 8; i++ {
		b := new(big.Int).SetUint64(uint64(kuwoKey[i]))
		b.Lsh(b, uint(i*8))
		key.Or(key, b)
	}
	sub := make([]*big.Int, 16)
	kuwoSubKeys(key, sub)

	n := len(src) / 8
	blocks := make([]*big.Int, n+1)
	for i := 0; i < n; i++ {
		var v int64
		for j := 0; j < 8; j++ {
			v |= int64(src[i*8+j]) << (j * 8)
		}
		blocks[i] = new(big.Int).SetInt64(v)
	}
	var tail int64
	for i := 0; i < len(src)%8; i++ {
		tail |= int64(src[n*8+i]) << (i * 8)
	}
	blocks[n] = new(big.Int).SetInt64(tail)

	out := make([]byte, len(blocks)*8)
	for i, b := range blocks {
		e := kuwoDes64(sub, b)
		for j := 0; j < 8; j++ {
			v := new(big.Int).Rsh(e, uint(j*8))
			v.And(v, new(big.Int).SetInt64(255))
			out[i*8+j] = byte(v.Int64())
		}
	}
	return out
}
