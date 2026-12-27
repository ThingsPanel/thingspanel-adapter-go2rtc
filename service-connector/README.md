# go2rtc 视频流状态连接器

查看 go2rtc 中已登记的视频流是否活跃，以及发布端和观看端的连接数量。插件通过 `/api/streams` 获取流状态，不显示视频画面、不控制摄像头，也不代替米家登录或建立摄像机会话。

[在 ThingsPanel 资源中心查看插件](https://r.thingspanel.cn/marketplace/plugins/device/go2rtc)

## 在 ThingsPanel 中接入

1. 管理员在平台可安装列表中查找 `go2rtc`，安装并确认服务运行。
2. 租户打开「设备接入 → 三方接入」，选择插件并新建接入点。按本文填写参数，将敏感凭据保存在受控配置中。
3. 保存并发现设备，选择目标视频流并绑定。打开设备详情，核对读数和单位，再等一次上报，检查更新时间。

## 配置

- `base_url`：go2rtc 的 HTTPS 根地址，例如 `https://camera-gateway.example:1984`。必须是可信 TLS 端点，不能带用户名、密码、路径或查询参数。
- `source_id`：此 go2rtc 接入点的稳定唯一编号。
- `username`、`password`：go2rtc Basic Auth（若启用）。密码通过配置表单作为密码字段输入，错误信息不会包含响应正文。
- `timeout_ms`：单次请求超时，100–10000 毫秒，默认 3000 毫秒。

连接器仅向配置地址发起带超时的 GET 请求，不跟随重定向，不接受非 200、无效 JSON 或超过 2 MiB 的响应。TLS 证书照常校验。仅支持 HTTPS。

## 设备和遥测

`/api/streams` 对象中每个流名作为 `remote_id`。`-sd`、`-lens1`、`-lens2` 后缀流不单独登记，避免将回看和拆分镜头重复显示为设备。对其余流上报：

| 字段 | 含义 |
| --- | --- |
| `active` | `producers` 非空为 1，否则为 0 |
| `producer_count` | go2rtc 当前 发布端数量 |
| `consumer_count` | go2rtc 当前 消费端数量 |

这反映 go2rtc 中的流状态，不保证摄像机本体在线，也不代表当前画面可播放。只读取已经由可信环境登记到 go2rtc 的流；连接器不会扫描局域网或猜测设备。

[许可证](LICENSE) · [版权与修改声明](NOTICE)
