package send_service

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// The SendMessage and SendStatus payloads used to encode the message, decode it
// into a map, add the media keys and encode it again. These tests keep that map
// path as the reference for the typed sentMediaMessage.

func legacySentMedia(t *testing.T, msg *waE2E.Message, base64 *string, omitted bool) []byte {
	t.Helper()
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m == nil {
		m = map[string]any{}
	}
	if omitted {
		m["base64Omitted"] = true
	}
	if base64 != nil {
		m["base64"] = *base64
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func decodeExact(t *testing.T, b []byte) any {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSentMediaMessageMatchesMapPath(t *testing.T) {
	empty := ""
	data := "aGVsbG8="
	cases := map[string]struct {
		msg     *waE2E.Message
		base64  *string
		omitted bool
	}{
		"image with base64": {&waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			Mimetype: proto.String("image/jpeg"), Caption: proto.String("hi"),
			FileLength: proto.Uint64(1234), MediaKey: []byte{1, 2}, MediaKeyTimestamp: proto.Int64(1767323045),
		}}, &data, false},
		"document omitted": {&waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
			FileName: proto.String("big.pdf"), FileLength: proto.Uint64(50 << 20),
		}}, nil, true},
		"empty base64":    {&waE2E.Message{AudioMessage: &waE2E.AudioMessage{PTT: proto.Bool(true)}}, &empty, false},
		"download failed": {&waE2E.Message{VideoMessage: &waE2E.VideoMessage{Seconds: proto.Uint32(3)}}, nil, false},
		"no message":      {nil, &data, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			typed, err := json.Marshal(&sentMediaMessage{Message: tc.msg, Base64: tc.base64, Base64Omitted: tc.omitted})
			if err != nil {
				t.Fatal(err)
			}
			legacy := legacySentMedia(t, tc.msg, tc.base64, tc.omitted)
			if !reflect.DeepEqual(decodeExact(t, legacy), decodeExact(t, typed)) {
				t.Fatalf("payloads differ\nlegacy: %s\ntyped:  %s", legacy, typed)
			}
		})
	}
}

// SendStatus now encodes the message directly; with nothing added, that is the
// same object as the round trip, except that large integers stay exact.
func TestStatusMessageEncodesLikeTheMapPath(t *testing.T) {
	msg := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("story"), FileLength: proto.Uint64(42)}}
	direct, _ := json.Marshal(msg)
	legacy := legacySentMedia(t, msg, nil, false)
	if !reflect.DeepEqual(decodeExact(t, legacy), decodeExact(t, direct)) {
		t.Fatalf("legacy %s, direct %s", legacy, direct)
	}

	big := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{FileLength: proto.Uint64(math.MaxUint64 - 1)}}
	typed, _ := json.Marshal(&sentMediaMessage{Message: big})
	if !bytes.Contains(typed, []byte(`"fileLength":18446744073709551614`)) {
		t.Fatalf("lost precision: %s", typed)
	}
}
