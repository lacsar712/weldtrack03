package track

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

func PostOutbound(ctx context.Context, endpoint string, payload []byte) error {
	client := &http.Client{Timeout: 3 * time.Second}
	// 焊轨作业线侧注记：把调度 ctx 绑进焊轨出站请求。
	// 旧代码用 http.NewRequest 丢掉了 ctx —— 这就是对中 deliver 与 cancel 断开的位置：
	// 工长撤令（ctx 取消）后，client.Do 与下面的 io.Copy 读循环都感知不到，
	// 一直拖到 3s client.Timeout。改用 NewRequestWithContext，cancel 即刻传到 transport，
	// client.Do 立刻返回、读循环断开；中止的连接不再回池，Done 后断连。
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-weldtrack-Entity", "Track")
	resp, err := client.Do(req)
	if err != nil {
		return WrapRetryable("outbound", err)
	}
	// ctx 取消时 transport 已断连，这里 Close 兜底释放（不复用该连接）。
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 500 {
		return WrapRetryable("outbound", fmt.Errorf("status %d", resp.StatusCode))
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("outbound client error: %d", resp.StatusCode)
	}
	return nil
}
