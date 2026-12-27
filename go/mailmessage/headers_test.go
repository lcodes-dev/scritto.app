package mailmessage

import "testing"

func TestBase64WithoutItsFinalEqualsSignsIsRead(t *testing.T) {
	for encoded, want := range map[string]string{"SGk=": "Hi", "SGk": "Hi", "SA": "H", "SGkh": "Hi!", "SGVs\r\nbG8": "Hello", "": ""} {
		if decoded := string(decodeTransferEncoding([]byte(encoded), "base64")); decoded != want {
			t.Errorf("%q reads as %q, want %q", encoded, decoded, want)
		}
	}
}
