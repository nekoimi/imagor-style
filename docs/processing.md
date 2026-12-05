# 图片处理参数

[文档首页](README.md) · [控制台使用](management.md) · [图片 URL](gateway.md)

样式编辑现在是独立页面：`/console/styles/new` 新建，`/console/styles/{style}` 编辑，可直接刷新或分享管理页面地址。参数分类使用 Tab 切换，每次显示一个分类，切换保留已填写的参数；叠加图参数也可独立切换分类。公开图片地址保持 `/{image-path}?style={style}` 与 `/fetch/{style}?url={absolute-url}`。

## 配置方式

基础参数负责尺寸、几何变换与默认编码。高级能力使用 `filters` 有序数组，按数组顺序传给 imagor；后台按类别显示步骤，编号代表全局顺序，上下按钮可跨类别调整顺序。同名步骤可重复。每层最多 50 个步骤，图像合成最多嵌套 3 层。

参数目录在 `shared/imagor-filters.json`，后端校验和前端表单使用同一份定义，避免前端显示但后端不识别。配置中的 `args` 为字符串数组，界面提供逐项输入，后端校验类型、枚举、范围与必填项。

## 基础参数

| 字段                                    | 含义                                                                                                |
| --------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `width`, `height`                       | 0–8192；0 按比例计算，`original` 模式可均为 0                                                       |
| `fit`                                   | `contain`, `cover`, `stretch`, `full-fit-in`, `adaptive-fit-in`, `adaptive-full-fit-in`, `original` |
| `position`                              | `center`, `top`, `bottom`, `left`, `right`, `smart`                                                 |
| `h_align`, `v_align`                    | 横向 `left/center/right`，纵向 `top/middle/bottom`，支持九宫格裁剪                                  |
| `h_flip`, `v_flip`                      | 水平、垂直翻转                                                                                      |
| `trim`, `trim_by`, `trim_tolerance`     | 去边开关、参考角 `top-left/bottom-right`、容差 0–255                                                |
| `crop`                                  | 缩放前裁剪，`left/top/right/bottom` 坐标；0–1 小数可表示比例                                        |
| `padding`                               | 缩放后留白，`left/top/right/bottom` 像素                                                            |
| `quality`                               | 默认质量 80；0 使用默认值；需要明确传入 `quality(0)` 时使用质量滤镜                                 |
| `format`                                | `jpeg/png/webp/avif/gif/heif/jxl/tiff/jp2/svg`；留空由 imagor 按原图及部署的自动格式策略决定        |
| `output`                                | 图片（空或 `image`）、元数据 JSON（`meta`）、参数 JSON（`params`）                                  |
| `source_color`                          | 可选纯色 / 透明画布，如 `ff8800`、`white`、`none`；需非零宽高，不读取原图                           |
| `width_expression`, `height_expression` | 仅供嵌套叠加图，`full` / `full-20` 等继承父画布尺寸表达式                                           |

## 全部处理步骤

### 画面效果

| 步骤                            | 参数顺序                      | 说明                                                      |
| ------------------------------- | ----------------------------- | --------------------------------------------------------- |
| `background_color` 透明背景色   | color                         | 为透明区域设置背景色，使用颜色名称或不带 # 的十六进制值。 |
| `fill` 画布填充                 | color                         | 填充空白或透明区域，支持颜色以及 auto、blur、none。       |
| `blur` 高斯模糊                 | amount                        | 高斯模糊强度 0–1000；动图支持取决于 imagor。              |
| `sharpen` 锐化                  | amount                        | 锐化强度 0–1000。                                         |
| `brightness` 亮度               | amount                        | 亮度增减百分比，-100–100。                                |
| `contrast` 对比度               | amount                        | 对比度增减百分比，-100–100。                              |
| `saturation` 饱和度             | amount                        | 饱和度增减百分比，-100–100。                              |
| `hue` 色相旋转                  | amount                        | 色相旋转角度，-360–360。                                  |
| `pixelate` 像素化               | amount                        | 像素块大小，1–8192。                                      |
| `rotate` 旋转                   | amount                        | 缩放后旋转角度，-360–360。                                |
| `grayscale` 灰度                | 无                            | 转换为灰度，保留透明通道。                                |
| `invert` 反色                   | 无                            | 反转 RGB 颜色，保留透明通道。                             |
| `round_corner` 圆角             | rx, ry（可选）, color（可选） | 圆角半径 0–8192；ry 留空沿用 rx，可选背景颜色。           |
| `rgb` RGB 通道调整              | r, g, b                       | 分别调整 R、G、B 通道，范围 -100–100。                    |
| `modulate` 亮度 / 饱和度 / 色相 | brightness, saturation, hue   | 亮度和饱和度增减 -100–100，色相旋转 -360–360。            |

### 尺寸裁剪

| 步骤                    | 参数顺序                                                | 说明                                                              |
| ----------------------- | ------------------------------------------------------- | ----------------------------------------------------------------- |
| `crop` 缩放后裁剪       | left, top, width, height                                | 0 到 1 之间的小数为比例，其余为像素。                             |
| `focal` 焦点 / 焦点区域 | region                                                  | 焦点如 0.5,0.5，区域如 0.1x0.1:0.9x0.9。                          |
| `proportion` 百分比缩放 | percentage                                              | 按百分比缩小，范围大于 0 且不超过 100。                           |
| `padding` 滤镜留白      | color, left, top（可选）, right（可选）, bottom（可选） | 颜色与四边像素留白，范围 0–8192；可选边值留空使用 imagor 默认。   |
| `trim` 滤镜去边         | tolerance, corner（可选）                               | 按指定参考角去边，容差 0–255；参考角为 top-left 或 bottom-right。 |
| `upscale` 允许放大      | 无                                                      | 允许 fit-in / adaptive-fit-in 放大；不能与 no_upscale 同时启用。  |
| `no_upscale` 禁止放大   | 无                                                      | 限制放大，不能与 upscale 同时启用。                               |
| `orient` 缩放前旋转     | angle                                                   | 缩放和裁剪之前旋转，仅 0、90、180、270。                          |

### 编码输出

| 步骤                     | 参数顺序 | 说明                                                                       |
| ------------------------ | -------- | -------------------------------------------------------------------------- |
| `format` 输出格式        | format   | 可选 jpeg、png、gif、webp、avif、heif、jxl、tiff、jp2、svg；取决于编码器。 |
| `quality` 编码质量       | quality  | PNG 不使用此质量参数。                                                     |
| `lossless` 无损编码      | 无       | 对支持的格式启用无损编码；实际行为由 imagor 编码器决定。                   |
| `max_bytes` 目标文件大小 | bytes    | 通过降低编码质量尝试满足目标体积。                                         |

### 动图文档

| 步骤                     | 参数顺序 | 说明                                         |
| ------------------------ | -------- | -------------------------------------------- |
| `max_frames` 最大帧数    | frames   | 加载的最大动图帧数，整数 1–10000。           |
| `page` 选择页 / 帧       | page     | 文档页 / 动图帧编号，从 1 开始，最大 10000。 |
| `dpi` PDF / SVG 渲染 DPI | dpi      | PDF / SVG 渲染分辨率，整数 1–2400。          |

### 色彩元数据

| 步骤                         | 参数顺序 | 说明                                         |
| ---------------------------- | -------- | -------------------------------------------- |
| `strip_exif` 移除 EXIF       | 无       | 移除 EXIF 元数据。                           |
| `strip_icc` 移除 ICC         | 无       | 移除 ICC 配置；imagor 按其处理逻辑维护颜色。 |
| `to_colorspace` 转换色彩空间 | profile  | 目标色彩配置为 srgb、p3 或 cmyk。            |
| `blurhash` BlurHash          | x, y     | 需要选择元数据 JSON 输出。                   |
| `thumbhash` ThumbHash        | 无       | 需要选择元数据 JSON 输出。                   |
| `avgcolor` 平均色            | 无       | 需要选择元数据 JSON 输出。                   |

### 水印合成

| 步骤                 | 参数顺序                                                                                                                                                         | 说明                                                               |
| -------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| `watermark` 图片水印 | url, x, y, alpha, width（可选）, height（可选）                                                                                                                  | 水印 URL 必须位于全局 fetch 白名单内；支持 repeat 平铺。           |
| `image` 图片叠加     | url, x, y, alpha（可选）, blend（可选）                                                                                                                          | 可展开独立的叠加图处理参数；所有远程图都经过签名回源和白名单校验。 |
| `text` 文字水印      | text, x, y, font（可选）, color（可选）, alpha（可选）, blend（可选）, width（可选）, align（可选）, justify（可选）, wrap（可选）, spacing（可选）, dpi（可选） | 中文字体需要安装在 imagor 容器中。                                 |

### 智能检测

| 步骤                           | 参数顺序                       | 说明                                   |
| ------------------------------ | ------------------------------ | -------------------------------------- |
| `redact` 矩形检测区域打码      | mode（可选）, strength（可选） | 需要 imagor 检测插件。                 |
| `redact_oval` 椭圆检测区域打码 | mode（可选）, strength（可选） | 需要 imagor 检测插件。                 |
| `draw_detections` 绘制检测框   | 无                             | 需要 imagor 检测插件；未配置时不生效。 |

### 响应控制

| 步骤                           | 参数顺序         | 说明                                                              |
| ------------------------------ | ---------------- | ----------------------------------------------------------------- |
| `attachment` 下载附件          | filename（可选） | 设置下载附件文件名；留空由 imagor 根据原图名称决定。              |
| `expire` 链接截止时间          | timestamp        | 截止后网关拒绝请求。                                              |
| `max_age` 上游缓存时长         | seconds          | 传给 imagor；公开稳定链接仍强制重新校验，不允许缓存覆盖发布更新。 |
| `preview` 跳过 imagor 结果存储 | 无               | 跳过 imagor 结果存储，后台预览会自动添加。                        |
| `raw` 返回未处理原图           | 无               | 跳过图像变换；网关仍执行来源校验，仅返回图像内容。                |
| `lang` 语言提示                | language         | 选择多语言 SVG 的语言，可填写 zh-CN 或 en,zh-CN。                 |

## 示例

```json
{
  "width": 400,
  "height": 400,
  "fit": "cover",
  "h_align": "left",
  "v_align": "top",
  "quality": 85,
  "format": "webp",
  "filters": [
    { "name": "fill", "args": ["white"] },
    { "name": "round_corner", "args": ["24"] },
    {
      "name": "text",
      "args": ["示例水印", "right", "bottom", "sans-bold-24", "white", "20"]
    },
    { "name": "strip_exif", "args": [] }
  ]
}
```

JPEG XL / HEIF / TIFF 等输出依赖 imagor 与 libvips 的编码器；部署缺失编码器时配置可以保存，但处理会失败。`redact`、`redact_oval`、`draw_detections` 依赖检测插件；未安装时不产生检测结果。中文水印需在 imagor 容器安装中文字体。某些滤镜对动图不生效，以对应版本官方文档为准。

### 图片合成

`watermark` 的第一个参数为完整 HTTP(S) 图片 URL。`image` 的第一个参数为完整 URL 或 `color:none` 等纯色图像，支持额外的 `image_parameters` 对叠加图进行独立处理。递归合成可在叠加图参数中继续添加 image 步骤，最多 3 层。原生 imagor path 不直接接受为参数，使用结构化配置编译为嵌套路径，避免内部地址和 URL 转义混杂。

```json
{
  "name": "image",
  "args": [
    "https://assets.example.com/logo.png",
    "right",
    "bottom",
    "10",
    "normal"
  ],
  "image_parameters": {
    "width": 100,
    "height": 100,
    "fit": "contain",
    "format": "png",
    "filters": [{ "name": "grayscale", "args": [] }]
  }
}
```

所有远程水印和叠加图都必须位于全局 fetch 白名单。网关将 URL 改写为内部签名回源地址，来源、DNS/IP 和每次跳转均会重新校验，撤销白名单即时阻断这些回源请求。URL 和文本无需手工转义，网关统一处理中文、空格、括号、逗号、百分号和签名 query。

### 元数据和响应控制

- `output: meta` 调用 imagor 的元数据端点，返回 JSON；可组合 `blurhash`、`thumbhash`、`avgcolor` 和检测步骤。后台在预览区以 JSON 显示，不将结果当作图片加载。
- `output: params` 返回网关解析后的公开参数、样式版本和原图来源 JSON，不调用 imagor，不包含内部签名地址。它不是公开代理 imagor 的 `/params` 调试接口。
- `attachment` 传递下载文件名，网关保留 `Content-Disposition`。后台预览仍通过 fetch 获取内容。
- `expire` 为固定 Unix 毫秒时间戳，到期后公开请求返回 403。固定时间戳发布后不会自动延长。
- `max_age` 参数传给 imagor，但外层稳定 URL 仍强制重新校验；不能通过该滤镜让 CDN 长期保留旧发布版本。
- `preview()` 让 imagor 跳过结果存储；后台预览自动追加。`raw()` 请求跳过 imagor 变换，网关仍校验回源来源与图像响应。默认源站原图入口独立，不调用 imagor。
- 元数据和参数 JSON 始终 `private, no-store`；fetch、后台预览也始终 `private, no-store`。
- PDF 允许通过内部回源进入 imagor 渲染，支持 DPI / 选择页；默认原图透传仍仅返回 `image/*`。

SVG 文档透传需要 `fit: original`、宽高与质量均为 0，不包含裁剪、留白、翻转或其他图像滤镜；可使用 format、lang、attachment、expire、max_age。SVG 清理由 imagor 执行，需要支持该能力的版本。

## 验证范围

单元测试覆盖全目录参数校验、几何操作顺序、滤镜顺序、中文文本与文件名转义、深拷贝发布快照、水印签名回源与白名单撤销、JSON 类型检查和过期控制。浏览器测试覆盖独立编辑页、组合滤镜保存刷新、排序、水印、JSON 预览和移动布局。

浏览器端到端测试的处理器为模拟服务，用于验证参数编译、签名及回源链路。另有可手动运行的完整部署测试脚本，使用固定 imagor 镜像验证基础 PNG 转换和元数据预览，不代表所有编码器和插件均被覆盖。部署时建议固定 imagor 版本并按业务图片验证。

官方参考：[图片端点](https://docs.imagor.net/image-endpoint)、[滤镜目录](https://docs.imagor.net/filters)。
