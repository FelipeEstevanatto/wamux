package whatsmeow_service

// The Message webhook payload is built as a typed struct (message_payload.go).
// It replaced a marshal -> map[string]any -> mutate -> marshal round trip; these
// tests keep that map path as the reference and compare the two field by field.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// extras is everything processEvent decides outside the event itself.
type extras struct {
	dest          string // validDestJID, "" when absent
	parsedType    string // utils.GetMessageType result
	stanzaID      string
	quoted        *waE2E.Message
	referral      json.RawMessage
	groupData     *types.GroupInfo
	base64        string
	mediaURL      string
	mimetype      *string
	base64Omitted bool
	mediaError    string
}

func (x extras) hasMedia() bool {
	return x.base64 != "" || x.mediaURL != "" || x.mimetype != nil || x.base64Omitted || x.mediaError != ""
}

// buildTyped fills the payload the way processEvent's Message case does.
func buildTyped(evt *events.Message, x extras) *messagePayload {
	p := newMessagePayload(evt)
	if x.dest != "" {
		p.setDestination(x.dest, evt.Info.IsGroup)
	}
	switch x.parsedType {
	case "edit":
		p.IsEdit, p.MessageType = true, "edit"
	case "revoke":
		p.IsRevoke, p.MessageType = true, "revoke"
	}
	if x.stanzaID != "" && x.quoted != nil {
		p.Quoted = &quotedPayload{StanzaID: x.stanzaID, QuotedMessage: x.quoted}
		p.IsQuoted = true
	}
	if len(x.referral) > 0 {
		p.Referral = x.referral
	}
	if x.hasMedia() {
		body := p.media()
		body.Base64Omitted = x.base64Omitted
		if x.mimetype != nil {
			body.setMimetype(*x.mimetype)
		}
		body.MediaURL, body.MediaError, body.Base64 = x.mediaURL, x.mediaError, x.base64
	}
	p.GroupData = x.groupData
	return p
}

// keepNewsletterStatus is the map path's IsNewsletterStatus fix-up.
func keepNewsletterStatus(data map[string]any) {
	info, ok := data["Info"].(map[string]any)
	if !ok {
		return
	}
	tag, _ := info["StanzaTag"].(string)
	info["IsNewsletterStatus"] = tag == "status"
}

// buildLegacy mirrors processEvent's map path for the same inputs.
func buildLegacy(evt *events.Message, x extras) map[string]any {
	encoded, _ := json.Marshal(evt)
	var dataMap map[string]any
	_ = json.Unmarshal(encoded, &dataMap)
	keepNewsletterStatus(dataMap)
	if x.dest != "" {
		dataMap["recipient"], dataMap["Recipient"] = x.dest, x.dest
		if !evt.Info.IsGroup {
			dataMap["chat"], dataMap["Chat"] = x.dest, x.dest
		}
	}
	switch x.parsedType {
	case "edit":
		dataMap["IsEdit"], dataMap["messageType"] = true, "edit"
	case "revoke":
		dataMap["IsRevoke"], dataMap["messageType"] = true, "revoke"
	}
	if x.stanzaID != "" && x.quoted != nil {
		dataMap["quoted"] = map[string]any{"stanzaID": x.stanzaID, "quotedMessage": x.quoted}
		dataMap["isQuoted"] = true
	}
	if len(x.referral) > 0 {
		dataMap["referral"] = x.referral
	}
	if x.hasMedia() {
		mm, ok := dataMap["Message"].(map[string]any)
		if !ok {
			mm = map[string]any{}
		}
		if x.base64Omitted {
			mm["base64Omitted"] = true
		}
		if x.mimetype != nil {
			mm["mimetype"] = *x.mimetype
		}
		if x.mediaURL != "" {
			mm["mediaUrl"] = x.mediaURL
		}
		if x.mediaError != "" {
			mm["mediaError"] = x.mediaError
		}
		if x.base64 != "" {
			mm["base64"] = x.base64
		}
		dataMap["Message"] = mm
	}
	if x.groupData != nil {
		dataMap["groupData"] = x.groupData
	}
	delete(dataMap, "RawMessage")
	return dataMap
}

// ---- differential test -----------------------------------------------------

func decodeNumbers(t testing.TB, b []byte) any {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func studyCorpus(t *testing.T) map[string]func() (*events.Message, extras) {
	contact := mustJID(t, testContact)
	group := mustJID(t, testGroup)
	return map[string]func() (*events.Message, extras){
		"text": func() (*events.Message, extras) { return inbound(t, "M1", "hello"), extras{} },
		"group with groupData": func() (*events.Message, extras) {
			e := inGroup(t, inbound(t, "M1", "hi"))
			return e, extras{groupData: &types.GroupInfo{JID: group, GroupName: types.GroupName{Name: "Team"}}, dest: group.String()}
		},
		"status stanza": func() (*events.Message, extras) {
			e := inbound(t, "M1", "story")
			e.Info.StanzaTag = "status"
			return e, extras{}
		},
		"dest on 1:1": func() (*events.Message, extras) { return inbound(t, "M1", "x"), extras{dest: contact.String()} },
		"edit": func() (*events.Message, extras) {
			e := inbound(t, "M1", "x")
			return e, extras{parsedType: "edit"}
		},
		"revoke": func() (*events.Message, extras) { return inbound(t, "M1", "x"), extras{parsedType: "revoke"} },
		"reply": func() (*events.Message, extras) {
			q := &waE2E.Message{Conversation: proto.String("original")}
			e := inbound(t, "M2", "")
			e.Message = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String("reply"), ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("M1"), QuotedMessage: q}}}
			return e, extras{stanzaID: "M1", quoted: q}
		},
		"referral": func() (*events.Message, extras) {
			return inbound(t, "M1", "ad"), extras{referral: json.RawMessage(`{"sourceUrl":"https://x","ctwaClid":"abc"}`)}
		},
		"image with base64": func() (*events.Message, extras) {
			e := inbound(t, "M1", "")
			e.Message = &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
				Mimetype: proto.String("image/jpeg"), Caption: proto.String("photo"),
				FileLength: proto.Uint64(123456), Height: proto.Uint32(1080), Width: proto.Uint32(1920),
				FileSHA256: []byte{1, 2, 3}, MediaKey: []byte{4, 5, 6}, MediaKeyTimestamp: proto.Int64(1767323045),
			}}
			return e, extras{base64: "aGVsbG8=", mimetype: proto.String("image/jpeg"), mediaURL: "https://s3/x.jpg"}
		},
		"large media omitted": func() (*events.Message, extras) {
			e := inbound(t, "M1", "")
			e.Message = &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Mimetype: proto.String("video/mp4"), Seconds: proto.Uint32(90)}}
			return e, extras{base64Omitted: true, mimetype: proto.String("video/mp4"), mediaURL: "/chat/media/M1"}
		},
		"media error": func() (*events.Message, extras) {
			e := inbound(t, "M1", "")
			e.Message = &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{FileName: proto.String("a.pdf")}}
			return e, extras{mediaError: "media SHA-256 mismatch"}
		},
		"document without a mimetype": func() (*events.Message, extras) {
			e := inbound(t, "M1", "")
			e.Message = &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{FileName: proto.String("a.bin")}}
			return e, extras{base64: "AAEC", mimetype: proto.String("")}
		},
		"no message": func() (*events.Message, extras) {
			e := inbound(t, "M1", "")
			e.Message = nil
			return e, extras{}
		},
		"edited message flag": func() (*events.Message, extras) {
			e := inbound(t, "M1", "new")
			e.IsEdit = true
			return e, extras{}
		},
		"location float": func() (*events.Message, extras) {
			e := inbound(t, "M1", "")
			e.Message = &waE2E.Message{LocationMessage: &waE2E.LocationMessage{
				DegreesLatitude: proto.Float64(-23.550520), DegreesLongitude: proto.Float64(-46.633308)}}
			return e, extras{}
		},
		"flags and raw message": func() (*events.Message, extras) {
			e := inbound(t, "M1", "x")
			e.IsEphemeral, e.IsViewOnce, e.RetryCount = true, true, 2
			e.RawMessage = &waE2E.Message{Conversation: proto.String("raw")}
			return e, extras{}
		},
	}
}

// The one intended difference: the map path decodes numbers into float64, so an
// integer above 2^53 reaches the webhook rounded. The typed path keeps it exact.
func TestTypedMessagePayloadKeepsLargeIntegers(t *testing.T) {
	evt := inbound(t, "M1", "")
	evt.Message = &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{FileLength: proto.Uint64(math.MaxUint64 - 1)}}

	legacy, _ := json.Marshal(buildLegacy(evt, extras{}))
	typed, _ := json.Marshal(buildTyped(evt, extras{}))
	if !bytes.Contains(legacy, []byte(`"fileLength":18446744073709552000`)) {
		t.Fatalf("expected the map path to round: %s", legacy)
	}
	if !bytes.Contains(typed, []byte(`"fileLength":18446744073709551614`)) {
		t.Fatalf("typed path lost precision: %s", typed)
	}
}

func TestTypedMessagePayloadMatchesMapPath(t *testing.T) {
	for name, build := range studyCorpus(t) {
		t.Run(name, func(t *testing.T) {
			evt, x := build()
			legacy, err := json.Marshal(buildLegacy(evt, x))
			if err != nil {
				t.Fatal(err)
			}
			evt2, x2 := build()
			typed, err := json.Marshal(buildTyped(evt2, x2))
			if err != nil {
				t.Fatal(err)
			}
			a, b := decodeNumbers(t, legacy), decodeNumbers(t, typed)
			if !reflect.DeepEqual(a, b) {
				for _, d := range jsonDiff("", a, b) {
					t.Error(d)
				}
			}
		})
	}
}

// jsonDiff lists the paths where two decoded JSON values differ.
func jsonDiff(path string, a, b any) []string {
	am, aok := a.(map[string]any)
	bm, bok := b.(map[string]any)
	if aok && bok {
		var out []string
		for k, av := range am {
			bv, ok := bm[k]
			if !ok {
				out = append(out, fmt.Sprintf("%s.%s only in legacy: %v", path, k, av))
				continue
			}
			out = append(out, jsonDiff(path+"."+k, av, bv)...)
		}
		for k, bv := range bm {
			if _, ok := am[k]; !ok {
				out = append(out, fmt.Sprintf("%s.%s only in typed: %v", path, k, bv))
			}
		}
		return out
	}
	if !reflect.DeepEqual(a, b) {
		return []string{fmt.Sprintf("%s: legacy %v, typed %v", path, a, b)}
	}
	return nil
}

// ---- benchmarks ------------------------------------------------------------

func benchCase(b *testing.B, name string) (*events.Message, extras) {
	t := &testing.T{}
	return studyCorpus(t)[name]()
}

func BenchmarkMessagePayloadMapPath(b *testing.B) {
	for _, name := range []string{"text", "group with groupData", "image with base64"} {
		evt, x := benchCase(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := json.Marshal(map[string]any{"event": "Message", "data": buildLegacy(evt, x)}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMessagePayloadTyped(b *testing.B) {
	for _, name := range []string{"text", "group with groupData", "image with base64"} {
		evt, x := benchCase(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := json.Marshal(map[string]any{"event": "Message", "data": buildTyped(evt, x)}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
