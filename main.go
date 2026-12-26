package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const baseURL = "https://api.infrai.cc/v1"

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    json.RawMessage `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type APIError struct {
	Status int
	Detail string
}

func (e *APIError) Error() string { return fmt.Sprintf("infrai response %d: %s", e.Status, e.Detail) }

type Client struct {
	key        string
	httpClient *http.Client
	baseURL    string
}

func NewClient(key string) *Client {
	return &Client{key: key, httpClient: &http.Client{Timeout: 15 * time.Second}, baseURL: baseURL}
}

func (c *Client) call(ctx context.Context, method, path string, query map[string]string, body any, out any) error {
	var bodyBytes []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyBytes = encoded
	}
	url := c.baseURL + path
	if len(query) > 0 {
		parts := make([]string, 0, len(query))
		for key, value := range query {
			parts = append(parts, key+"="+value)
		}
		url += "?" + strings.Join(parts, "&")
	}
	for attempt := 0; attempt < 4; attempt++ {
		var payload io.Reader
		if body != nil {
			payload = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, url, payload)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.httpClient.Do(req)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return readErr
		}
		var env envelope
		if err := json.Unmarshal(data, &env); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			delay := time.Duration(1<<attempt) * 100 * time.Millisecond
			if retryAfter, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && retryAfter > 0 {
				delay = time.Duration(retryAfter) * time.Second
			}
			time.Sleep(delay)
			continue
		}
		if !env.OK {
			return &APIError{Status: res.StatusCode, Detail: string(env.Error)}
		}
		if res.StatusCode >= 500 {
			return &APIError{Status: res.StatusCode, Detail: "server response"}
		}
		if out != nil && len(env.Data) > 0 {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return errors.New("request retry limit reached")
}

type zone struct {
	ZoneID string `json:"zone_id"`
}
type record struct {
	ZoneID     string `json:"zone_id"`
	RecordType string `json:"record_type"`
	Name       string `json:"name"`
	Content    string `json:"content"`
	TTL        int    `json:"ttl"`
	Priority   int    `json:"priority,omitempty"`
	RecordID   string `json:"record_id"`
}

type CreatorInput struct {
	Domain        string
	DeliveryHost  string
	SubscriberTXT string
	ContentDigest string
}

func stableID(domain, name string) string {
	sum := sha256.Sum256([]byte(domain + "\x00" + name))
	return hex.EncodeToString(sum[:])[:24]
}

func chooseRecord(name, content string) record {
	typeName := "CNAME"
	if strings.HasPrefix(name, "_subscribers.") || strings.HasPrefix(content, "v=") {
		typeName = "TXT"
	}
	return record{RecordType: typeName, Name: name, Content: content, TTL: 300}
}

func PublishCreator(ctx context.Context, client *Client, input CreatorInput) (string, error) {
	if input.Domain == "" || input.DeliveryHost == "" || input.SubscriberTXT == "" {
		return "", errors.New("domain, delivery host, and subscriber TXT are required")
	}
	var current zone
	err := client.call(ctx, http.MethodGet, "/dns/domain/get", map[string]string{"domain": input.Domain}, nil, &current)
	if err != nil {
		if apiErr, ok := err.(*APIError); !ok || apiErr.Status >= 500 {
			return "", err
		}
	}
	if current.ZoneID == "" {
		if err = client.call(ctx, http.MethodPost, "/dns/domain/add", nil, map[string]string{"domain": input.Domain}, &current); err != nil {
			return "", err
		}
	}
	if current.ZoneID == "" {
		return "", errors.New("domain response did not include zone_id")
	}
	records := []record{
		chooseRecord("_delivery."+input.Domain, input.DeliveryHost),
		chooseRecord("_subscribers."+input.Domain, input.SubscriberTXT),
	}
	for i := range records {
		records[i].ZoneID = current.ZoneID
		records[i].RecordID = stableID(input.Domain, records[i].Name)
		if err := client.call(ctx, http.MethodPut, "/dns/record/upsert", nil, records[i], nil); err != nil {
			return "", err
		}
	}
	return current.ZoneID, nil
}

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		fmt.Fprintln(os.Stderr, "INFRAI_API_KEY is required")
		os.Exit(1)
	}
	input := CreatorInput{Domain: "creator.example", DeliveryHost: "downloads.example.net", SubscriberTXT: "creator-subscriber=v1"}
	zoneID, err := PublishCreator(context.Background(), NewClient(key), input)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("published creator records for zone", zoneID)
}
