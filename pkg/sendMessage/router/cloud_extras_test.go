package router

import (
	"errors"
	"testing"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	send_service "github.com/felipeestevanatto/wamux/pkg/sendMessage/service"
)

func carouselCard(buttons ...send_service.CarouselButtonStruct) send_service.CarouselCardStruct {
	return send_service.CarouselCardStruct{
		Header:  send_service.CarouselCardHeaderStruct{ImageUrl: "https://i/1"},
		Body:    send_service.CarouselCardBodyStruct{Text: "card"},
		Buttons: buttons,
	}
}

func TestCloudCarouselMapping(t *testing.T) {
	msg, err := cloudCarousel(&send_service.CarouselStruct{
		Number: "5511888888888", Body: "Pick",
		Cards: []send_service.CarouselCardStruct{
			carouselCard(send_service.CarouselButtonStruct{Type: "REPLY", DisplayText: "Buy", Id: "b1"}),
			carouselCard(send_service.CarouselButtonStruct{Type: "url", DisplayText: "Site", Id: "https://x"}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if msg.Cards[0].QuickReplies[0].ID != "b1" || msg.Cards[1].URLButton.URL != "https://x" {
		t.Fatalf("cards = %+v", msg.Cards)
	}

	refused := []*send_service.CarouselStruct{
		{Footer: "x", Cards: []send_service.CarouselCardStruct{carouselCard()}},
		{Cards: []send_service.CarouselCardStruct{{Header: send_service.CarouselCardHeaderStruct{Title: "t", ImageUrl: "https://i"}}}},
		{Cards: []send_service.CarouselCardStruct{carouselCard(send_service.CarouselButtonStruct{Type: "CALL", Id: "+1"})}},
	}
	for i, data := range refused {
		if _, err := cloudCarousel(data); !errors.Is(err, channel.ErrUnsupported) {
			t.Errorf("case %d: %v", i, err)
		}
	}
}

func TestCloudOnlySendsRefuseWhatsAppWeb(t *testing.T) {
	r := &Router{}
	web := &instance_model.Instance{Integration: string(channel.KindWhatsAppWeb)}
	if _, err := r.SendLocationRequest(&send_service.LocationRequestStruct{Number: "1", Body: "x"}, web); !errors.Is(err, channel.ErrUnsupported) {
		t.Fatalf("location request: %v", err)
	}
	if _, err := r.SendCallButton(&send_service.CallButtonStruct{Number: "1", Body: "x"}, web); !errors.Is(err, channel.ErrUnsupported) {
		t.Fatalf("call button: %v", err)
	}
	if _, err := r.SendAddress(&send_service.AddressMessageStruct{Number: "1", Body: "x"}, web); !errors.Is(err, channel.ErrUnsupported) {
		t.Fatalf("address: %v", err)
	}
}
