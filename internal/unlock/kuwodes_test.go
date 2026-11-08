package unlock

import (
	"encoding/base64"
	"testing"
)

// Kuwo decrypts its queries with a DES of its own, so the ciphertext has
// to match byte for byte: the vectors are UnblockNeteaseMusic's, which the
// service accepts.
func TestKuwoEncrypt(t *testing.T) {
	for _, c := range []struct{ plain, cipher string }{
		{"12345678", "Njw+DTAxpGxqY0iIU+Qd0Q=="},
		{
			"user=0&corp=kuwo&source=kwplayer_ar_5.1.0.0_B_jiakong_vh.apk&p2p=1&type=convert_url2&sig=0&format=mp3&rid=317730",
			"3HxQnWXTNdQ6RbicYxLOyHAu64fVpKoBz43BshH4RFaGBPBi+8dZdGuvz4Hu9TAfA75CH9prKR/wLP/IiYIvJoWxgCvU/gETNIqiGvqcuuscRcbgESVmpm7oNjCqzuWEIZJuWAS1Zw6KvowHzX+Ej2pjSIhT5B3R",
		},
		{
			"user=0&corp=kuwo&source=kwplayer_ar_5.1.0.0_B_jiakong_vh.apk&p2p=1&type=convert_url2&sig=0&format=flac|mp3&rid=228908",
			"3HxQnWXTNdQ6RbicYxLOyHAu64fVpKoBz43BshH4RFaGBPBi+8dZdGuvz4Hu9TAfA75CH9prKR/wLP/IiYIvJoWxgCvU/gETNIqiGvqcuuscRcbgESVmpm7oNjCqzuWEmni7EF7zTNCAPna0dP91xBCaFS2G4KPH",
		},
	} {
		got := base64.StdEncoding.EncodeToString(kuwoEncrypt([]byte(c.plain)))
		if got != c.cipher {
			t.Errorf("encrypt %q:\n got %s\nwant %s", c.plain, got, c.cipher)
		}
	}
}
