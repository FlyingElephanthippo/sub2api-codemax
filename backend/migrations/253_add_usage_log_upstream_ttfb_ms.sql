-- 上游 HTTP 首个响应字节耗时。历史记录和未采集到首字节的请求保留 NULL。
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS upstream_ttfb_ms INTEGER;
