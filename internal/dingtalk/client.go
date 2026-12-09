// Package dingtalk sends text messages to a configured DingTalk group robot.
package dingtalk

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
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
		return errors.New("加签密钥或关键词格式无效（关键词最多 64 字，且必须为单行）")
	}
	if c.Webhook == "" && !c.Enabled {
		return nil
	}
	_, err := robotURL(c.Webhook)
	return err
}

func robotURL(raw string) (*url.URL, error) {
	invalid := errors.New("请填写钉钉机器人的 HTTPS Webhook，地址需为 oapi.dingtalk.com/robot/send 并含 access_token")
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
		return errors.New("无法编码钉钉消息")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return errors.New("无法创建钉钉推送请求")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "Go desktop client")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("无法连接钉钉，请检查网络连接")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("钉钉返回 HTTP %d", res.StatusCode)
	}
	var response struct {
		Code *int `json:"errcode"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 32<<10)).Decode(&response); err != nil || response.Code == nil {
		return errors.New("钉钉返回了无法识别的响应")
	}
	if *response.Code != 0 {
		return fmt.Errorf("钉钉拒绝了消息（错误码 %d），请检查机器人安全设置", *response.Code)
	}
	return nil
}
