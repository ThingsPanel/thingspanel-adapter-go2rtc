# go2rtc 视频流状态连接器

[在 ThingsPanel 资源中心查看go2rtc的接入说明](https://r.thingspanel.cn/marketplace/plugins/device/go2rtc)

本连接器通过已授权的 go2rtc 实例读取 `/api/streams`，把已登记的视频流映射为 ThingsPanel 设备，并只上报流状态计数。它不读取视频画面、不控制摄像头，也不代替米家登录或建立摄像机会话。

## 配置

- `base_url`：go2rtc 的 HTTPS 根地址，例如 `https://camera-gateway.example:1984`。必须是可信 TLS 端点，不能带用户名、密码、路径或查询参数。
- `source_id`：此 go2rtc 接入点的稳定唯一编号。
- `username`、`password`：go2rtc Basic Auth（若启用）。密码通过配置表单作为密码字段输入，错误信息不会包含响应正文。
- `timeout_ms`：单次请求超时，100–10000 毫秒，默认 3000 毫秒。

连接器仅向配置地址发起带超时的 GET 请求，不跟随重定向，不接受非 200、无效 JSON 或超过 2 MiB 的响应。TLS 证书照常校验。生产构建拒绝 HTTP；只有显式 `-tags tpsim` 的测试构建可连本地模拟器。

## 设备和遥测

`/api/streams` 对象中每个流名作为 `remote_id`。`-sd`、`-lens1`、`-lens2` 后缀流不单独登记，避免将回看和拆分镜头重复显示为设备。对其余流上报：

| 字段 | 含义 |
| --- | --- |
| `active` | `producers` 非空为 1，否则为 0 |
| `producer_count` | go2rtc 当前 producer 数量 |
| `consumer_count` | go2rtc 当前 consumer 数量 |

这反映 go2rtc 中的流状态，不保证摄像机本体在线，也不代表当前画面可播放。只读取已经由可信环境登记到 go2rtc 的流；连接器不会扫描局域网或猜测设备。

## 本地模拟器

模拟器只用 Python 3 标准库，监听 `0.0.0.0:1984`：

```sh
python3 live/sim.py
GOMAXPROCS=2 go test -tags tpsim ./...
```

容器验收时把模拟器主机名设为 `sim-go2rtc`，并将 `live/case.json` 的 config 传给连接器。样例固定提供 `camera01`，其数值预期在该文件中。Python 模拟器不访问真实网络或摄像头。

## 许可和来源

本插件为 GPL-3.0-only，见 [LICENSE](LICENSE)。只读 API 响应结构和摄像头流命名参考 MiHomeHub `Services/CameraMedia/CameraGo2Rtc.cs`（Feiyu，提交 `a73bd5937b8a4578ea0eda41739b5fb4fdfba292`，GPL-3.0-only）。本连接器自行实现 ThingsPanel 映射、TLS 校验和只读采集，未复制该文件源码；细节见 [NOTICE](NOTICE)。
