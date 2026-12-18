package mda

// Port of crates/mda/src/langsmith/channels.rs: Channel Service subscriptions,
// which destination an app installation's events go to.

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Channel Service routes, under Client.PublicPlatformBase.
const pathChannelSubscriptions = "/v2/channels/subscriptions"

func pathChannelSubscription(subscriptionID string) string {
	return pathChannelSubscriptions + "/" + subscriptionID
}

// channelIngressURL is the Channel Service ingress a provider sends an app's
// requests to.
func channelIngressURL(base, tenantID, provider, appID string) string {
	return fmt.Sprintf("%s/v2/channels/ingress/%s/%s/%s", strings.TrimRight(base, "/"), tenantID, provider, appID)
}

// channelSubscriptionPageSize is one page: an installation has one
// subscription per destination, and an agent's app sends to one deployment.
const channelSubscriptionPageSize = "100"

// ChannelSubscription is where one app installation's events go.
type ChannelSubscription struct {
	ID          string                  `json:"id"`
	Destination SubscriptionDestination `json:"destination"`
}

// SubscriptionDestination is the URL a subscription sends events to.
type SubscriptionDestination struct {
	URL string `json:"url"`
}

// SubscribeChannel sends the installation's events to url. Subscribing again
// to the same URL returns the existing subscription; another URL adds one.
func (c *Client) SubscribeChannel(ctx context.Context, appID, externalID, url string) (ChannelSubscription, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return ChannelSubscription{}, err
	}
	payload := orderedObjectOf(
		"app_id", appID,
		"external_id", externalID,
		"destination", orderedObjectOf("type", "url", "url", url),
	)
	value, err := c.Request(ctx, base, http.MethodPost, pathChannelSubscriptions, nil, payload)
	if err != nil {
		return ChannelSubscription{}, err
	}
	var subscription ChannelSubscription
	if err := decodeInto(value, &subscription); err != nil {
		return ChannelSubscription{}, fmt.Errorf("failed to decode the channel subscription: %w", err)
	}
	return subscription, nil
}

// ChannelSubscriptions lists the installation's subscriptions.
func (c *Client) ChannelSubscriptions(ctx context.Context, appID, externalID string) ([]ChannelSubscription, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	params := []Param{{Key: "app_id", Value: appID}, {Key: "external_id", Value: externalID}, {Key: "page_size", Value: channelSubscriptionPageSize}}
	value, err := c.Request(ctx, base, http.MethodGet, pathChannelSubscriptions, params, nil)
	if err != nil {
		return nil, err
	}
	var page struct {
		Items *[]ChannelSubscription `json:"items"`
	}
	if err := decodeInto(value, &page); err != nil {
		return nil, fmt.Errorf("failed to decode the installation's channel subscriptions: %w", err)
	}
	if page.Items == nil {
		return nil, fmt.Errorf("failed to decode the installation's channel subscriptions: %w", errMissingField("items"))
	}
	return *page.Items, nil
}

// DeleteChannelSubscription stops sending a subscription's events. Already
// gone counts as deleted.
func (c *Client) DeleteChannelSubscription(ctx context.Context, subscriptionID string) error {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return err
	}
	_, _, err = c.RequestOptional(ctx, base, http.MethodDelete, pathChannelSubscription(subscriptionID), nil, nil)
	return err
}

// errMissingField is the decode error for a response without a required
// field.
func errMissingField(name string) error {
	return fmt.Errorf("missing field `%s`", name)
}
