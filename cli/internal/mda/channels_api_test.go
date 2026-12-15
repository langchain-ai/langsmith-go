package mda

import (
	"context"
	"reflect"
	"testing"
)

const testSubscription = `{"id":"sub-1","app_id":"app-1","external_id":"T123","destination":{"type":"url","url":"https://agent.example/channels/slack/events"},"created_at":"2026-12-03T00:00:00Z"}`

func TestSubscribingSendsTheInstallationAndItsURL(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{201, testSubscription})
	created, err := stubClient(t, stub).SubscribeChannel(context.Background(), "app-1", "T123", "https://agent.example/channels/slack/events")
	if err != nil || created.ID != "sub-1" {
		t.Fatalf("created = %+v, err = %v", created, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "POST" || sent.Path != "/v2/channels/subscriptions" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	const want = `{"app_id":"app-1","external_id":"T123","destination":{"type":"url","url":"https://agent.example/channels/slack/events"}}`
	if sent.Body != want {
		t.Fatalf("body = %s", sent.Body)
	}
}

func TestListingAsksForTheInstallationsSubscriptions(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"items":[` + testSubscription + `],"next_cursor":null}`})
	subscriptions, err := stubClient(t, stub).ChannelSubscriptions(context.Background(), "app-1", "T123")
	if err != nil {
		t.Fatal(err)
	}
	want := []ChannelSubscription{{ID: "sub-1", Destination: SubscriptionDestination{URL: "https://agent.example/channels/slack/events"}}}
	if !reflect.DeepEqual(subscriptions, want) {
		t.Fatalf("subscriptions = %+v", subscriptions)
	}
	sent := stub.recorded()[0]
	if sent.Method != "GET" || sent.Path != "/v2/channels/subscriptions" || sent.Query != "app_id=app-1&external_id=T123&page_size=100" {
		t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}
}

func TestDeletingASubscriptionThatIsGoneSucceeds(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{404, `{"detail":"not found"}`})
	if err := stubClient(t, stub).DeleteChannelSubscription(context.Background(), "sub-1"); err != nil {
		t.Fatal(err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "DELETE" || sent.Path != "/v2/channels/subscriptions/sub-1" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
}
