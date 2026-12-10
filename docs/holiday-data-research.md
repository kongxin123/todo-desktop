# 中国大陆节假日与补班数据调研

**结论（2026-12-10 核验）：可以自动更新。** 建议接入 [NateScarlet/holiday-cn](https://github.com/NateScarlet/holiday-cn#readme) 的年度静态 JSON。它是社区项目依据国务院办公厅通知整理的**全国安排**，不是政务官方 API，也不覆盖地方或单位自行安排。`papers` 可追溯原文；抽核了[国务院办公厅 2026 年通知](https://www.gov.cn/zhengce/zhengceku/202511/content_7047091.htm)的元旦安排：1 月 1–3 日放假调休，1 月 4 日上班，与数据一致；其余日期及 2027 年原公告未逐项核对。

## 下载与许可

[README](https://github.com/NateScarlet/holiday-cn#通过互联网使用) 文档列出以下地址，替换 `{YYYY}` 后用 HTTPS `GET`，无需账号或 API 密钥：

- GitHub Raw：`https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/{YYYY}.json`。[2026](https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/2026.json) 和 [2027](https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/2027.json) 实测均为 200，正文是 JSON（响应类型 `text/plain`）；2026 响应含 `ETag`、`max-age=300`，用该 ETag 发 `If-None-Match` 实测返回 304。
- jsDelivr：`https://cdn.jsdelivr.net/gh/NateScarlet/holiday-cn@master/{YYYY}.json`。[2026](https://cdn.jsdelivr.net/gh/NateScarlet/holiday-cn@master/2026.json) 实测为 200、`application/json`，含 `ETag`，响应宣告客户端缓存 7 天（`max-age=604800`）、共享缓存 12 小时（`s-maxage=43200`）。这些是本次观测，不是更新时效承诺；未在中国大陆用户网络实测可达性。
- [仓库 MIT 许可](https://github.com/NateScarlet/holiday-cn/blob/master/LICENSE) 无担保；随应用打包或镜像分发时保留 `Copyright (c) 2019 NateScarlet` 与许可声明。该许可未单列数据条款，不等于对政府公告原文再授权。

## 字段与徽标

[Schema](https://github.com/NateScarlet/holiday-cn/blob/master/schema.json) 要求 `year`（数值，README 约定为整数）、`papers`（原文 URL 字符串数组）、`days`（对象数组）。每条必须有 `name`、`date`（两个字符串，实际日期为 `YYYY-MM-DD`）和 `isOffDay`（布尔值）。实测文件另有 `$schema`、`$id` 元信息。以下为 2026 Raw 原响应的两条记录：

```json
{
  "$schema": "https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/schema.json",
  "$id": "https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/2026.json",
  "year": 2026,
  "papers": ["https://www.gov.cn/zhengce/zhengceku/202511/content_7047091.htm"],
  "days": [
    {"name": "元旦", "date": "2026-01-01", "isOffDay": true},
    {"name": "元旦", "date": "2026-01-04", "isOffDay": false}
  ]
}
```

- 显式 `true` 显示「休」（含放假调休），显式 `false` 显示「班」（补班）。无记录不加徽标，按原有平日／周末显示；[README](https://github.com/NateScarlet/holiday-cn#注意事项) 说明仅与假期相连的普通周末可能省略。
- **文件按公告标题年份，而非日期年份划分。** [2019.json](https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/2019.json) 实测含 2018-12-29「班」及 2018-12-30、31「休」。显示 Y 年 12 月时读取 Y 和 Y+1 文件，按实际日期合并；不能因某条日期跨年就丢弃。

## 接入建议

- 首选 Raw；jsDelivr 可作为备用，但可能滞后。若部署网络需稳定访问，[上游建议自建静态镜像](https://github.com/NateScarlet/holiday-cn#通过互联网使用)；也可随应用附上已核验快照供首次离线使用。客户端只请求固定的数据地址，不上传任务或用户资料。
- 按年持久化最近一次有效数据及来源、同步时间；启动或切到新年份时按需检查，已有数据可每 24 小时复查。按 URL 保存 ETag，304 复用缓存；200 先校验年份、真实日期、布尔值及非空内容，再原子替换。超时、非成功响应或空／异常数据保留旧缓存；无缓存时提示节假日数据未同步，不推算补班。
- [CI](https://github.com/NateScarlet/holiday-cn/blob/master/.github/workflows/main.yml) 每日安排更新，[发布脚本](https://github.com/NateScarlet/holiday-cn/blob/master/scripts/update.py) 默认处理当年及次年，数据变化时发布。[解析源码](https://github.com/NateScarlet/holiday-cn/blob/master/scripts/fetch.py) 依赖上游公告格式并含人工例外；次年未找到公告时可生成 `papers: []`、`days: []` 的有效 JSON。不能把 200 或文件存在当作已公布，也不应把 CDN 内容直接覆盖已知较新的缓存。
