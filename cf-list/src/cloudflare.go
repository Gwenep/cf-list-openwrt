package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type cfItem struct {
	ID      string `json:"id,omitempty"`
	IP      string `json:"ip"`
	Comment string `json:"comment,omitempty"`
}

type cfError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cfEnvelope struct {
	Success    bool            `json:"success"`
	Errors     []cfError       `json:"errors"`
	Result     json.RawMessage `json:"result"`
	ResultInfo struct {
		Cursors struct {
			After string `json:"after"`
		} `json:"cursors"`
	} `json:"result_info"`
}

type cfClient struct {
	base   string
	token  string
	client *http.Client
	log    *logger
}

func newCFClient(cfg *Config, log *logger) *cfClient {
	return &cfClient{
		base:  fmt.Sprintf("%s/accounts/%s/rules/lists/%s", cfg.APIBase, cfg.AccountID, cfg.ListID),
		token: cfg.APIToken,
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				TLSHandshakeTimeout: 10 * time.Second,
				IdleConnTimeout:     30 * time.Second,
				ForceAttemptHTTP2:   true,
			},
		},
		log: log,
	}
}

// do 带重试的请求：遇到网络错误 / 429 / 5xx 会重试 3 次
func (c *cfClient) do(ctx context.Context, method, path string, body any, out any) error {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		retry, err := c.once(ctx, method, path, payload, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry {
			return err
		}
		c.log.debugf("Cloudflare 请求失败（第 %d 次），稍后重试: %v", attempt+1, err)
	}
	return lastErr
}

func (c *cfClient) once(ctx context.Context, method, path string, payload []byte, out any) (retry bool, err error) {
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "cf-list/"+progVersion)

	resp, err := c.client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return true, err
	}

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return true, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}

	var env cfEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return false, fmt.Errorf("HTTP %d，响应无法解析: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	if !env.Success {
		var msgs []string
		for _, e := range env.Errors {
			msgs = append(msgs, fmt.Sprintf("%d %s", e.Code, e.Message))
		}
		if len(msgs) == 0 {
			msgs = append(msgs, fmt.Sprintf("HTTP %d", resp.StatusCode))
		}
		return false, fmt.Errorf("Cloudflare API 报错: %s", strings.Join(msgs, "; "))
	}
	if out != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return false, fmt.Errorf("解析 result 失败: %v", err)
		}
	}
	if out != nil {
		// 让调用方能拿到 result_info（分页游标）
		if s, ok := out.(*cfPage); ok {
			s.after = env.ResultInfo.Cursors.After
		}
	}
	return false, nil
}

type cfPage struct {
	items []cfItem
	after string
}

func (p *cfPage) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &p.items)
}

func (c *cfClient) listItems(ctx context.Context) ([]cfItem, error) {
	var all []cfItem
	cursor := ""
	for page := 0; page < 1000; page++ {
		path := "/items"
		if cursor != "" {
			q := url.Values{}
			q.Set("cursor", cursor)
			path += "?" + q.Encode()
		}
		var page_ cfPage
		if err := c.do(ctx, http.MethodGet, path, nil, &page_); err != nil {
			// 分页游标失效时，至少返回已经拿到的数据
			if len(all) > 0 {
				c.log.warnf("获取列表项分页失败（已有 %d 项）: %v", len(all), err)
				break
			}
			return nil, err
		}
		all = append(all, page_.items...)
		if page_.after == "" || page_.after == cursor {
			break
		}
		cursor = page_.after
	}
	return all, nil
}

func (c *cfClient) deleteItems(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	body := struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}{}
	for _, id := range ids {
		var it struct {
			ID string `json:"id"`
		}
		it.ID = id
		body.Items = append(body.Items, it)
	}
	return c.do(ctx, http.MethodDelete, "/items", body, nil)
}

func (c *cfClient) addItems(ctx context.Context, items []cfItem) error {
	if len(items) == 0 {
		return nil
	}
	return c.do(ctx, http.MethodPost, "/items", items, nil)
}
