// Package dingtalk sends text messages to a configured DingTalk group robot.
package dingtalk

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"todo-desktop/internal/i18n"
)

const robotHost = "oapi.dingtalk.com"
const robotPath = "/robot/send"

type Config struct {
	Enabled bool   `json:"enabled"`
	Webhook string `json:"webhook,omitempty"`
	Secret  string `json:"secret,omitempty"`
	Keyword string `json:"keyword,omitempty"`
}

func (c Config) Validate() error {
	if len(c.Secret) > 512 || utf8.RuneCountInString(c.Keyword) > 64 || strings.ContainsAny(c.Keyword, "\x00\r\n") {
		return i18n.Error("dingtalk.error.credentials")
	}
	if c.Webhook == "" && !c.Enabled {
		return nil
	}
	_, err := robotURL(c.Webhook)
	return err
}

func robotURL(raw string) (*url.URL, error) {
	invalid := i18n.Error("dingtalk.error.webhook")
	if len(raw) > 2048 {
		return nil, invalid
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, robotHost) ||
		u.EscapedPath() != robotPath || u.User != nil || u.Fragment != "" {
		return nil, invalid
	}
	query, err := url.ParseQuery(u.RawQuery)
	tokens := query["access_token"]
	if err != nil || len(query) != 1 || len(tokens) != 1 || strings.TrimSpace(tokens[0]) == "" {
		return nil, invalid
	}
	return &url.URL{
		Scheme: "https", Host: robotHost, Path: robotPath,
		RawQuery: url.Values{"access_token": {tokens[0]}}.Encode(),
	}, nil
}

var client = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// Send does not check Enabled so a user can explicitly test an unsaved config.
// No errors expose the webhook, signing secret, response text or task content.
func Send(ctx context.Context, c Config, message string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	u, err := robotURL(c.Webhook)
	if err != nil {
		return err
	}
	if c.Secret != "" {
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		mac := hmac.New(sha256.New, []byte(c.Secret))
		_, _ = mac.Write([]byte(ts + "\n" + c.Secret))
		q := u.Query()
		q.Set("timestamp", ts)
		q.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		u.RawQuery = q.Encode()
	}
	if c.Keyword != "" {
		message = c.Keyword + "\n" + message
	}
	body, err := json.Marshal(struct {
		Kind string            `json:"msgtype"`
		Text map[string]string `json:"text"`
	}{"text", map[string]string{"content": message}})
	if err != nil {
		return i18n.Error("dingtalk.error.encodeMessage")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return i18n.Error("dingtalk.error.createRequest")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "Go desktop client")
	res, err := client.Do(req)
	if err != nil {
		return i18n.Error("dingtalk.error.connect")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return i18n.Error("dingtalk.error.httpStatus", res.StatusCode)
	}
	var response struct {
		Code *int `json:"errcode"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 32<<10)).Decode(&response); err != nil || response.Code == nil {
		return i18n.Error("dingtalk.error.invalidResponse")
	}
	if *response.Code != 0 {
		return i18n.Error("dingtalk.error.rejected", *response.Code)
	}
	return nil
}
