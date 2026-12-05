package gateway

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

//go:embed error.html
var errorHTML string

var errorTemplate = template.Must(template.New("image-error").Parse(errorHTML))

type imageError struct {
	Status  int      `json:"status"`
	Code    string   `json:"code"`
	Title   string   `json:"title"`
	Message string   `json:"message"`
	Hints   []string `json:"hints"`
}

func describeError(reason string, status int) imageError {
	e := imageError{Status: status, Code: "image_unavailable", Title: "暂时无法显示图片", Message: "图片请求未能完成。", Hints: []string{"请检查原图是否存在、样式是否已发布，以及图片处理服务和源站是否可用。"}}
	switch reason {
	case "invalid image path":
		e.Code, e.Title, e.Message = "invalid_image_path", "图片路径不正确", "需要指定具体的图片文件，不能只填写目录或服务地址。"
		e.Hints = []string{"请填写相对于样式绑定源站目录的具体图片路径。", "路径中不能包含 ..、反斜杠或连续斜杠；特殊字符需要正常 URL 编码。"}
	case "expected exactly one style query parameter":
		e.Code, e.Title, e.Message = "invalid_style_parameter", "样式参数不正确", "路径图片地址需要且只能带一个非空的 style 参数。"
		e.Hints = []string{"请指定一个已发布的 style 名称；尺寸和滤镜由样式决定。", "删除多余、重复或空的 query 参数后重试。"}
	case "image route not found", "expected exactly one absolute url query parameter", "expected an absolute HTTP(S) source URL", "invalid source URL":
		e.Code, e.Title, e.Message = "invalid_source_url", "原图地址不正确", "fetch 需要一个完整的 HTTP(S) 原图地址，不能填写相对路径。"
		e.Hints = []string{"请通过 URLSearchParams 编码完整原图 URL 一次。", "只保留一个非空 url 参数，不要附加尺寸或其他处理参数。"}
	case "invalid query parameters":
		e.Code, e.Title, e.Message = "invalid_query", "图片参数无法解析", "查询参数格式或 URL 编码不正确。"
		e.Hints = []string{"使用标准 URL / URLSearchParams 构造地址，避免手工拼接或重复编码。"}
	case "published style not found", "style not found", "preview style unavailable":
		e.Code, e.Title, e.Message = "style_unavailable", "样式尚未生效", "指定的样式不存在、尚未发布，或已被暂停。"
		e.Hints = []string{"检查 style 名称是否正确。", "请联系服务管理员确认样式已发布且处于启用状态。"}
	case "style source not configured or paused", "style source unavailable", "preview source unavailable":
		e.Code, e.Title, e.Message = "style_source_unavailable", "样式源站不可用", "该发布版本没有可用的源站目录，或关联源站已暂停。"
		e.Hints = []string{"在样式中选择启用的源站并重新发布。", "仅使用 fetch 的样式请通过完整原图 URL 访问。"}
	case "default source not configured":
		e.Code, e.Title, e.Message = "default_source_missing", "请指定图片样式", "当前没有配置无样式原图访问使用的默认源站。"
		e.Hints = []string{"为图片地址添加 ?style=已发布样式名称，并在样式中选择源站。"}
	case "source not allowed", "overlay source not allowed":
		e.Code, e.Title, e.Message = "source_not_allowed", "图片来源未被允许", "原图或叠加图片的地址不在允许访问的来源目录内。"
		e.Hints = []string{"在网关设置中核对远程来源白名单的协议、域名、端口和目录。", "原图发生跳转时，跳转目标也必须在允许目录内。"}
	case "style link expired":
		e.Code, e.Title, e.Message = "style_expired", "图片样式已过期", "该样式设置的访问截止时间已经到达。"
		e.Hints = []string{"请联系服务管理员确认样式有效期。"}
	case "source is not an image":
		e.Code, e.Title, e.Message = "unsupported_source_type", "原图内容不是图片", "源站返回的内容类型不符合图片要求。"
		e.Hints = []string{"确认原图地址没有返回登录页、错误页面或其他文件，并检查 Content-Type。"}
	case "source image too large", "image URL too long":
		e.Code, e.Title, e.Message = "image_limit_exceeded", "图片请求超出限制", "原图大小或请求地址长度超出网关允许范围。"
		e.Hints = []string{"单张原图不超过 32 MiB，请求地址不超过 16 KiB。"}
	case "method not allowed":
		e.Code, e.Title, e.Message = "method_not_allowed", "请求方式不受支持", "图片入口只支持 GET 和 HEAD 请求。"
	case "invalid source request", "invalid source signature", "invalid source token", "invalid preview source":
		e.Code, e.Title, e.Message = "invalid_source_request", "内部回源请求无效", "此地址是内部签名回源接口，不是公开图片入口。"
		e.Hints = []string{"请使用正常图片路径或 fetch 地址；回源异常请核对网关与 imagor 的签名配置。"}
	case "gateway configuration unavailable", "gateway configuration invalid", "gateway disabled":
		e.Code, e.Title, e.Message = "gateway_unavailable", "图片网关暂不可用", "网关配置暂时无法读取、未启用或未通过校验。"
		e.Hints = []string{"请管理员检查服务配置、数据库连接及后端日志。"}
	case "source unavailable", "image processor unavailable", "image unavailable":
		if status == http.StatusNotFound {
			e.Code, e.Title, e.Message = "image_not_found", "没有找到图片", "源站或图片处理服务未找到请求的图片。"
			e.Hints = []string{"检查原图路径、文件名和源站目录是否正确，确认原图仍然存在。"}
		} else if status == http.StatusGatewayTimeout || status == http.StatusRequestTimeout {
			e.Code, e.Title, e.Message = "image_timeout", "图片加载超时", "源站读取或图片处理未能在规定时间内完成。"
			e.Hints = []string{"稍后重试；持续超时请检查源站网络和 imagor 处理负载。"}
		} else {
			e.Code, e.Title, e.Message = "image_processing_failed", "图片加载或处理失败", "源站读取或图片处理服务返回异常，暂时无法提供图片。"
			e.Hints = []string{"检查原图是否可访问、imagor 是否可用，以及镜像是否支持当前处理参数。", "管理员可通过服务日志检查具体原因。"}
		}
	}
	return e
}

func accepts(r *http.Request, contentType string) bool {
	for _, item := range strings.Split(r.Header.Get("Accept"), ",") {
		mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(item))
		if err == nil && mediaType == contentType {
			if q, ok := params["q"]; ok {
				quality, err := strconv.ParseFloat(q, 64)
				if err != nil || quality <= 0 {
					continue
				}
			}
			return true
		}
	}
	return false
}

// ErrorResponse also serves failures before a database-backed gateway compiles.
// Error content uses only curated messages, never signed URLs or upstream bodies.
func ErrorResponse(w http.ResponseWriter, r *http.Request, reason string, status int) {
	fail(w, r, reason, status)
}

func errorBody(r *http.Request, reason string, status int) (string, []byte) {
	info := describeError(reason, status)
	var body []byte
	contentType := "text/plain; charset=utf-8"
	if accepts(r, "text/html") {
		var buffer bytes.Buffer
		_ = errorTemplate.Execute(&buffer, info)
		body, contentType = buffer.Bytes(), "text/html; charset=utf-8"
	} else if accepts(r, "application/json") {
		body, _ = json.Marshal(struct {
			imageError
			Error string `json:"error"`
		}{info, info.Message + " " + strings.Join(info.Hints, " ")})
		contentType = "application/json; charset=utf-8"
	} else {
		body = []byte(info.Title + "：" + info.Message + "\n" + strings.Join(info.Hints, "\n") + "\n")
	}
	return contentType, body
}

func errorHeaders(headers http.Header, contentType string) {
	for _, key := range []string{"Content-Encoding", "Content-Length", "Content-Disposition", "ETag", "Last-Modified", "Expires", "Content-Range", "Accept-Ranges"} {
		headers.Del(key)
	}
	headers.Set("Content-Type", contentType)
	headers.Set("Cache-Control", "no-store")
	headers.Set("Vary", "Accept")
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Referrer-Policy", "no-referrer")
	headers.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
}

func fail(w http.ResponseWriter, r *http.Request, reason string, status int) {
	contentType, body := errorBody(r, reason, status)
	errorHeaders(w.Header(), contentType)
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}
