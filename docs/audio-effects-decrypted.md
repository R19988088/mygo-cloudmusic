# 网易云音乐 Mac 版音效模型解密与对齐记录

日期：2026-12-06
客户端：`/Applications/NeteaseMusic.app` 3.1.12.3444
目标：把此前只能看到开关、IR 长度却无法出声的预设，按原版模型补进 MyGo。

## 结论

1. `.ncae` 预设已经在 Mac 客户端里解出，不依赖 Windows 自动点击。
2. 8 个纯卷积预设的冲激响应（IR）全部拿到，嵌入 MyGo 后帧数、采样率、字节内容与客户端解出的 WAV 完全一致。
3. 30 个预设全部有可执行的 DSP 单元，不再有“只能看不能响”的预设。
4. Mac 客户端的「音效」入口已确认可用：播放页底部 `...` →「音效」→ 音效面板；未改包、未注入、未提权。
5. 已做同曲 A/B：客户端的 FIR 是“干声 + 湿声”的叠加，不是把干声整体替换。按实测把 MyGo 的卷积湿声比例定为 0.2，避免冲激响应把整体电平抬高约 6 dB。
6. `go build .`、`go test ./internal/...` 均通过；`go test ./...` 仍会因为 `scripts/audioeffects-*` 是 Windows-only（`syscall.NewLazyDLL`）而在 macOS 上构建失败，这与播放器代码无关。
7. 30 项顺序与 CVIP 胶囊已补进 MyGo 弹层；CVIP 只标注，不拦截播放。

## `.ncae` 的解开方式

容器头：

| 偏移 | 类型 | 含义 |
| --- | --- | --- |
| 0 | 4 字节 | `NCAE` |
| 4 | u32 | 载荷长度 |
| 12 | u16 | 版本 |
| 14 | u16 | 效果类型（1=JSON，2=WAV） |
| 16 | u8 | key 长度 |
| 17 | key | 密钥 |
| 17+keyLen | 载荷 | 密文 |

密钥处理：去掉 `key[4]`，其余字节与 `key[4]` 异或。之后不是标准 RC4：KSA 在 x86_64 切片的 `0x1007ce900`，crypt 在 `0x1007cea22`，`decryptAudioEffect:effect:effectType:` 内部包装在 `0x1007ced18`。用 Unicorn 直接模拟这三个函数，密文解出后是 raw deflate，解压即得明文。

## 8 个纯卷积预设的 IR

全部 44100 Hz，字节内容与 `presets/decrypted/p*.wav` 一致。

| 预设 | 解密文件 | 嵌入文件 | 帧数 | 时长 | 声道/格式 |
| --- | --- | --- | --- | --- | --- |
| 超重低音 | p01.wav | chaozhongdiyin.wav | 356 | 8.07 ms | 立体声 float32 |
| 复古收音机 | p05.wav | fugushouyinji.wav | 2048 | 46.44 ms | 单声道 float32 |
| 高解析人声 | p06.wav | gaojiexirensheng.wav | 512 | 11.61 ms | 单声道 PCM16 |
| 怀旧卡带机 | p07.wav | huaijiukataiji.wav | 1835 | 41.61 ms | 立体声 PCM16 |
| 录音棚立体声 | p12.wav | luyinpeng.wav | 1810 | 41.04 ms | 立体声 float32 |
| 震撼全景 | p23.wav | zhenhanquanjing.wav | 933 | 21.16 ms | 立体声 float32 |
| HiFi电子管 | p25.wav | hifidianziguan.wav | 1093 | 24.78 ms | 立体声 float32 |
| HiFi现场 | p26.wav | hifixianchang.wav | 4096 | 92.88 ms | 立体声 float32 |

## 其余 22 个预设

p00、p02、p03、p04、p08、p09、p10、p11、p13、p14、p15、p16、p17、p18、p19、p20、p21、p22、p24、p27、p28、p29 解出为 JSON，包含：

- `eq`：10 段图形均衡，`eqs` 为各段 dB；
- `bt`：Bass/Treble 搁架；
- `rvb`：ER + RVB + TC 三段混响参数与输入/输出电平；
- `se`：Presence、Stereoizer、SpectrumShaper、Ambience；
- `rotate`：360°环绕的 velocity；
- `aev2`：仅 p16 清澈人声带完整 v2 链（rvb/se/peq/limiter/bt/eq/cmp）。MyGo 已接入它的 10 段 EQ、5 个开启的参量 EQ 带和一个峰值限幅器。

## 30 项顺序与 CVIP

顺序直接取自 Windows 3.1.12 客户端「音效」面板，MyGo 的 `audioEffects` 与它逐项一致。`CVIP` 是客户端的黑胶会员胶囊，标在需要黑胶会员的音效名旁边；MyGo 目前只做标注，不把音效锁在会员后面。

| # | 音效 | 模型 | CVIP |
| --- | --- | --- | --- |
| 1 | 3D环绕 | p29 JSON | — |
| 2 | 清澈人声 | p16 JSON（v2 链） | — |
| 3 | 高解析人声 | p06 IR 512 | ● |
| 4 | 360°环绕 | p00 JSON | ● |
| 5 | 超重低音 | p01 IR 356 | — |
| 6 | LiveHouse现场 | p27 JSON | — |
| 7 | 水晶立体声 | p17 JSON | — |
| 8 | 动感电音 | p03 JSON | ● |
| 9 | HiFi现场 | p26 IR 4096 | ● |
| 10 | 迷幻电音 | p14 JSON | — |
| 11 | 震撼全景 | p23 IR 933 | — |
| 12 | 婉约古风 | p18 JSON | — |
| 13 | 环绕立体声 | p08 JSON | — |
| 14 | HiFi电子管 | p25 IR 1093 | ● |
| 15 | 教堂混响 | p10 JSON | — |
| 16 | 怀旧卡带机 | p07 IR 1835 | ● |
| 17 | NINEONE#专属音效 | p28 JSON | ● |
| 18 | 纯净ACG | p02 JSON | — |
| 19 | 摇滚经典 | p21 JSON | ● |
| 20 | 专辑定制音效 | p24 JSON | — |
| 21 | 复古收音机 | p05 IR 2048 | ● |
| 22 | 毛不易专属音效 | p13 JSON | ● |
| 23 | 录音棚立体声 | p12 IR 1810 | — |
| 24 | 音乐厅 | p22 JSON | — |
| 25 | 演唱会现场 | p20 JSON | — |
| 26 | 独享立体声 | p04 JSON | — |
| 27 | 狂嗨LIVE | p11 JSON | — |
| 28 | 民谣音效 | p15 JSON | — |
| 29 | 极重低音 | p09 JSON | — |
| 30 | 嘻哈音效 | p19 JSON | — |

- 已确认带 CVIP 的十项：高解析人声、360°环绕、动感电音、HiFi现场、HiFi电子管、怀旧卡带机、NINEONE#专属音效、摇滚经典、复古收音机、毛不易专属音效。
- 用户在 Windows 面板截了上半部和中下部，最后一行「民谣音效 / 极重低音 / 嘻哈音效」只露出卡片顶部，没有露出胶囊；当前按未带 CVIP 处理。若客户端实际带标，把对应名称加进 `internal/app/ui_effects.go` 的 `cvipEffects` 即可。
- UI 用 2 列排 30 项，按行优先仍是上面的顺序；每项带 CVIP 时在名字右侧显示一个灰色胶囊，关掉音效时胶囊一起变淡。

## MyGo 侧实现

- `internal/player/effect.go`：新增 `Presence`、`Rotate`、`FIR`；新增 `firUnit` 双声道直接卷积、`resampleFIR` 到歌曲采样率、`rotateUnit` 慢速左右交叉淡化。`FIR.Mix` 为湿声比例，未设置时取 0.2，卷积输出与干声按 0.8/0.2 叠加。
- `internal/app/preset_ir.go`：`go:embed preset_ir/*.wav`，解析 RIFF 的 float32/PCM16、单/双声道。
- `internal/app/ui_effects.go`：30 项顺序与客户端一致；`cvipEffects` 标出十项黑胶会员音效，弹层在名字右侧画 CVIP 胶囊，不做会员拦截。
- `internal/app/presets_effect.go`：30 条完整预设表，8 个 IR 在 `init()` 挂到对应 `Effect`。
- 处理顺序按客户端参数 dump 调整：混响 → Presence/Width → Rotate → 图形 EQ/Bass/Treble → 参量 EQ → FIR → 限幅/softClip。
- `internal/app/presets_effect_test.go`：检查 30 个预设都有 Effect、8 个 IR 的帧数与 44100 Hz、IR 非静音且无 NaN/Inf。

## 目前仍是近似的部分

- p16 的 `aev2` 已接入 10 段 EQ、5 个参量 EQ 带和峰值限幅（阈值 -0.8 dB、比例 4、release 120 ms）；attack 未做 look-ahead，由末端 `softClip` 兜底。
- `se.ambience` 的 0/1/2/3/6 没有随包 IR，`ambienceRoom` 用衰减/密度/扩散近似的房间代替。
- `rotate` 用交叉淡化近似 HRTF 旋转，不是原版双耳卷积。
- p16 之外的预设仍用默认 `softClip` 兜底。
- 8 个 IR 的字节内容已对齐，但每个预设的湿声比例是否都为 0.2 还没有逐一听测；0.2 是由「高解析人声」实测反推的全局默认值。
- `FilterType` 6/8 按 peaking、4 low shelf、9 high shelf 仍是推断。

## Mac 客户端实测与 A/B

- 入口：播放页底部 `...` →「音效」→ 音效面板（播放页和主界面底栏都能打开；主界面底栏的「高解析人声」标签也可打开已存在的面板）。
- 面板确认有「音效 / 设备适配 / 均衡器」三个 Tab，官方精选里可见智能音效、8D环绕、高解析人声、360°环绕、超重低音、摇滚经典、清澈人声等卡片；选中后顶部显示「正在使用：高解析人声」。
- 用同一首《临江仙·卜算子·定风波》做同段录音（麦克风，非系统内录）：
  - 客户端「高解析人声」对比关闭：RMS 0.0277 → 0.0327，约 +1.4 dB；1–2 kHz 相对能量从 0.169 升到 0.250，2–4 kHz 从 0.008 升到 0.039。
  - MyGo 旧实现（IR 直接替换干声）对比关闭：RMS 0.0082 → 0.0165，约 +6.1 dB；1–2 kHz 从 0.050 升到 0.111。频率走向对，但整体电平抬得过头。
  - 按这两组数，客户端更接近“干声为主、卷积为辅”：0.8 干 + 0.2 湿时，旧实现 `2.0×` 的卷积增益约变成 `1.2×`（+1.6 dB），与客户端 +1.4 dB 基本吻合。MyGo 已按此加入 `FIR.Mix = 0.2` 默认；这是电平对齐模型，不代表原版内部一定就是固定 0.2。
- 录音文件保留在 `/tmp/net_off_0.wav`、`/tmp/net_zero.wav`、`/tmp/my_off_1m.wav`、`/tmp/my_hi_1m.wav`、`/tmp/my_wet_1m.wav`。麦克风录音会受房间和系统音量影响，因此只用同一段落内“关/开”的相对变化判断，不用绝对电平判断。

## 验证

```bash
cd "/Users/ddd/Documents/ai/mygo 云音乐"
/Users/ddd/Documents/ai/toolchains/go/bin/go build .
/Users/ddd/Documents/ai/toolchains/go/bin/go test ./internal/...
```

`go test ./...` 在 macOS 上会额外编译 `scripts/audioeffects-*`，这三个工具用了 Windows 的 `syscall.NewLazyDLL`，会失败；它们不参与播放器构建。

4096 tap 卷积基准：2 秒音频约 0.528 秒（Apple M5，单核约 3.8 倍实时）。
