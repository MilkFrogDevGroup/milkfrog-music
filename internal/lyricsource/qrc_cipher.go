// Copyright Lyricify Lyrics Helper contributors (WXRIW).
// Adapted from Decrypter/Qrc/DESHelper.cs, licensed under Apache-2.0.
// See LICENSE.Lyricify and NOTICE.txt. The DES key schedule is intentionally
// nonstandard: little-endian 32-bit words and the original D-half PC2 offset.
package lyricsource

import "encoding/binary"

var qrcSBoxes = [8][64]byte{
	{14, 4, 13, 1, 2, 15, 11, 8, 3, 10, 6, 12, 5, 9, 0, 7, 0, 15, 7, 4, 14, 2, 13, 1, 10, 6, 12, 11, 9, 5, 3, 8, 4, 1, 14, 8, 13, 6, 2, 11, 15, 12, 9, 7, 3, 10, 5, 0, 15, 12, 8, 2, 4, 9, 1, 7, 5, 11, 3, 14, 10, 0, 6, 13},
	{15, 1, 8, 14, 6, 11, 3, 4, 9, 7, 2, 13, 12, 0, 5, 10, 3, 13, 4, 7, 15, 2, 8, 15, 12, 0, 1, 10, 6, 9, 11, 5, 0, 14, 7, 11, 10, 4, 13, 1, 5, 8, 12, 6, 9, 3, 2, 15, 13, 8, 10, 1, 3, 15, 4, 2, 11, 6, 7, 12, 0, 5, 14, 9},
	{10, 0, 9, 14, 6, 3, 15, 5, 1, 13, 12, 7, 11, 4, 2, 8, 13, 7, 0, 9, 3, 4, 6, 10, 2, 8, 5, 14, 12, 11, 15, 1, 13, 6, 4, 9, 8, 15, 3, 0, 11, 1, 2, 12, 5, 10, 14, 7, 1, 10, 13, 0, 6, 9, 8, 7, 4, 15, 14, 3, 11, 5, 2, 12},
	{7, 13, 14, 3, 0, 6, 9, 10, 1, 2, 8, 5, 11, 12, 4, 15, 13, 8, 11, 5, 6, 15, 0, 3, 4, 7, 2, 12, 1, 10, 14, 9, 10, 6, 9, 0, 12, 11, 7, 13, 15, 1, 3, 14, 5, 2, 8, 4, 3, 15, 0, 6, 10, 10, 13, 8, 9, 4, 5, 11, 12, 7, 2, 14},
	{2, 12, 4, 1, 7, 10, 11, 6, 8, 5, 3, 15, 13, 0, 14, 9, 14, 11, 2, 12, 4, 7, 13, 1, 5, 0, 15, 10, 3, 9, 8, 6, 4, 2, 1, 11, 10, 13, 7, 8, 15, 9, 12, 5, 6, 3, 0, 14, 11, 8, 12, 7, 1, 14, 2, 13, 6, 15, 0, 9, 10, 4, 5, 3},
	{12, 1, 10, 15, 9, 2, 6, 8, 0, 13, 3, 4, 14, 7, 5, 11, 10, 15, 4, 2, 7, 12, 9, 5, 6, 1, 13, 14, 0, 11, 3, 8, 9, 14, 15, 5, 2, 8, 12, 3, 7, 0, 4, 10, 1, 13, 11, 6, 4, 3, 2, 12, 9, 5, 15, 10, 11, 14, 1, 7, 6, 0, 8, 13},
	{4, 11, 2, 14, 15, 0, 8, 13, 3, 12, 9, 7, 5, 10, 6, 1, 13, 0, 11, 7, 4, 9, 1, 10, 14, 3, 5, 12, 2, 15, 8, 6, 1, 4, 11, 13, 12, 3, 7, 14, 10, 15, 6, 8, 0, 5, 9, 2, 6, 11, 13, 8, 1, 4, 10, 7, 9, 5, 0, 15, 14, 2, 3, 12},
	{13, 2, 8, 4, 6, 15, 11, 1, 10, 9, 3, 14, 5, 0, 12, 7, 1, 15, 13, 8, 10, 3, 7, 4, 12, 5, 6, 11, 0, 14, 9, 2, 7, 11, 4, 1, 9, 12, 14, 2, 0, 6, 10, 13, 15, 3, 5, 8, 2, 1, 14, 7, 4, 10, 8, 13, 15, 12, 9, 0, 3, 5, 6, 11},
}

var qrcIP = []uint{58, 50, 42, 34, 26, 18, 10, 2, 60, 52, 44, 36, 28, 20, 12, 4, 62, 54, 46, 38, 30, 22, 14, 6, 64, 56, 48, 40, 32, 24, 16, 8, 57, 49, 41, 33, 25, 17, 9, 1, 59, 51, 43, 35, 27, 19, 11, 3, 61, 53, 45, 37, 29, 21, 13, 5, 63, 55, 47, 39, 31, 23, 15, 7}
var qrcFP = []uint{40, 8, 48, 16, 56, 24, 64, 32, 39, 7, 47, 15, 55, 23, 63, 31, 38, 6, 46, 14, 54, 22, 62, 30, 37, 5, 45, 13, 53, 21, 61, 29, 36, 4, 44, 12, 52, 20, 60, 28, 35, 3, 43, 11, 51, 19, 59, 27, 34, 2, 42, 10, 50, 18, 58, 26, 33, 1, 41, 9, 49, 17, 57, 25}
var qrcE = []uint{32, 1, 2, 3, 4, 5, 4, 5, 6, 7, 8, 9, 8, 9, 10, 11, 12, 13, 12, 13, 14, 15, 16, 17, 16, 17, 18, 19, 20, 21, 20, 21, 22, 23, 24, 25, 24, 25, 26, 27, 28, 29, 28, 29, 30, 31, 32, 1}
var qrcP = []uint{16, 7, 20, 21, 29, 12, 28, 17, 1, 15, 23, 26, 5, 18, 31, 10, 2, 8, 24, 14, 32, 27, 3, 9, 19, 13, 30, 6, 22, 11, 4, 25}
var qrcPC1 = []uint{57, 49, 41, 33, 25, 17, 9, 1, 58, 50, 42, 34, 26, 18, 10, 2, 59, 51, 43, 35, 27, 19, 11, 3, 60, 52, 44, 36, 63, 55, 47, 39, 31, 23, 15, 7, 62, 54, 46, 38, 30, 22, 14, 6, 61, 53, 45, 37, 29, 21, 13, 5, 28, 20, 12, 4}
var qrcPC2 = []uint{13, 16, 10, 23, 0, 4, 2, 27, 14, 5, 20, 9, 22, 18, 11, 3, 25, 7, 15, 6, 26, 19, 12, 1, 40, 51, 30, 36, 46, 54, 29, 39, 50, 44, 32, 47, 43, 48, 38, 55, 33, 52, 45, 41, 49, 35, 28, 31}

func qrcPermute(v uint64, bits uint, table []uint) uint64 {
	var out uint64
	for _, p := range table {
		out = out<<1 | ((v >> (bits - p)) & 1)
	}
	return out
}
func qrcRead(b []byte) uint64 {
	return uint64(binary.LittleEndian.Uint32(b))<<32 | uint64(binary.LittleEndian.Uint32(b[4:]))
}
func qrcKeys(key []byte, decrypt bool) [16]uint64 {
	k := qrcPermute(qrcRead(key), 64, qrcPC1)
	c, d := uint32(k>>28)<<4, uint32(k&0xfffffff)<<4
	var keys [16]uint64
	for i, shift := range []uint{1, 1, 2, 2, 2, 2, 2, 2, 1, 2, 2, 2, 2, 2, 2, 1} {
		c = (c<<shift | c>>(28-shift)) & 0xfffffff0
		d = (d<<shift | d>>(28-shift)) & 0xfffffff0
		var sub uint64
		for j, p := range qrcPC2 {
			var bit uint32
			if j < 24 {
				bit = (c >> (31 - p)) & 1
			} else {
				bit = (d >> (31 - (p - 27))) & 1
			}
			sub = sub<<1 | uint64(bit)
		}
		at := i
		if decrypt {
			at = 15 - i
		}
		keys[at] = sub
	}
	return keys
}
func qrcDES(dst, src []byte, keys [16]uint64) {
	state := qrcPermute(qrcRead(src), 64, qrcIP)
	left, right := uint32(state>>32), uint32(state)
	for _, key := range keys {
		expanded := qrcPermute(uint64(right), 32, qrcE) ^ key
		var s uint32
		for i := range 8 {
			six := byte(expanded>>(42-6*i)) & 63
			row := (six & 32) | ((six & 1) << 4)
			col := (six >> 1) & 15
			s = s<<4 | uint32(qrcSBoxes[i][row|col])
		}
		left, right = right, left^uint32(qrcPermute(uint64(s), 32, qrcP))
	}
	v := qrcPermute(uint64(right)<<32|uint64(left), 64, qrcFP)
	binary.LittleEndian.PutUint32(dst, uint32(v>>32))
	binary.LittleEndian.PutUint32(dst[4:], uint32(v))
}
func qrcDecryptBlocks(dst, src []byte) {
	key := []byte(qqKey)
	a, b, c := qrcKeys(key[16:], true), qrcKeys(key[8:], false), qrcKeys(key, true)
	for i := 0; i < len(src); i += 8 {
		qrcDES(dst[i:i+8], src[i:i+8], a)
		qrcDES(dst[i:i+8], dst[i:i+8], b)
		qrcDES(dst[i:i+8], dst[i:i+8], c)
	}
}
