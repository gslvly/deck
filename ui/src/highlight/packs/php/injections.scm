; PHP 外面的 HTML 被代码隔成好几块，拼起来当一篇解析
((text) @injection.content
  (#set! injection.language "html")
  (#set! injection.combined))

; /** 开头的注释里还有 @param 这类标记
((comment) @injection.content
  (#match? @injection.content "^/\\*\\*")
  (#set! injection.language "doccomment-php"))
